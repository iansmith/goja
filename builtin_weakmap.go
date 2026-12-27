package goja

import (
	"runtime"
	"sync"
	"weak"
)

// weakMapRefs is what a key has: its value in each weakMap it is in. An entry lives as long as the key, and does not
// keep the key alive if the value refers to it. weakMapKeys.release removes it once the weakMap is gone.
type weakMapRefs struct {
	sync.Mutex
	first weakMapEntry                  // most keys are in one weakMap, if keys is nil it is not in use
	more  map[*weakMapKeys]weakMapEntry // the other entries
}

type weakMapEntry struct {
	keys  *weakMapKeys
	value Value
	idx   int // in keys.keys
}

func newWeakMapRefs() *weakMapRefs {
	return &weakMapRefs{}
}

// get returns the entry for keys, if there is none its keys is nil. It is to be called with the lock held, as are put and
// remove.
func (r *weakMapRefs) get(keys *weakMapKeys) weakMapEntry {
	if r.first.keys == keys {
		return r.first
	}
	return r.more[keys]
}

// put adds the entry, or replaces the one for the same weakMap.
func (r *weakMapRefs) put(entry weakMapEntry) {
	if r.first.keys != entry.keys {
		_, exists := r.more[entry.keys]
		if exists || r.first.keys != nil {
			if r.more == nil {
				r.more = make(map[*weakMapKeys]weakMapEntry)
			}
			r.more[entry.keys] = entry
			return
		}
	}
	r.first = entry
}

func (r *weakMapRefs) remove(keys *weakMapKeys) {
	if r.first.keys == keys {
		r.first = weakMapEntry{}
	} else {
		delete(r.more, keys)
		if len(r.more) == 0 {
			r.more = nil // a map does not shrink
		}
	}
}

// weakMapKeys has the keys of a weakMap, and stands for it in the keys, so that these do not keep the map alive. Keys that
// are gone, or have been removed from the map, stay in the list until it is full.
//
// It is locked before any weakMapRefs is.
type weakMapKeys struct {
	keys []weak.Pointer[weakMapRefs]
	sync.Mutex
}

// weakMapMinKeys is the least length of a list of keys that is looked through for those that are gone.
const weakMapMinKeys = 32

// add appends refs to the list, and returns its index.
func (k *weakMapKeys) add(refs *weakMapRefs) int {
	if len(k.keys) == cap(k.keys) && len(k.keys) >= weakMapMinKeys {
		k.compact()
	}
	k.keys = append(k.keys, weak.Make(refs))
	return len(k.keys) - 1
}

// compact removes the keys that are gone. If that is less than half of them the next append makes room for twice as many,
// so a key costs the same however many there are.
func (k *weakMapKeys) compact() {
	n := 0
	for _, p := range k.keys {
		refs := p.Value()
		if refs == nil {
			continue
		}
		k.keys[n] = p
		refs.Lock()
		entry := refs.get(k)
		entry.idx = n
		refs.put(entry)
		refs.Unlock()
		n++
	}
	keys := k.keys[:n]
	if n > cap(keys)/2 {
		keys = append(make([]weak.Pointer[weakMapRefs], 0, cap(keys)*2), keys...)
	} else {
		clear(k.keys[n:])
	}
	k.keys = keys
}

// release removes the entries of a weakMap that is gone, to ensure that keys do not keep values alive after that.
func (k *weakMapKeys) release() {
	k.Lock()
	for _, p := range k.keys {
		if refs := p.Value(); refs != nil {
			refs.Lock()
			refs.remove(k)
			refs.Unlock()
		}
	}
	k.keys = nil
	k.Unlock()
}

type weakMap struct {
	keys *weakMapKeys // nil until the first set()
}

func (wm *weakMap) set(refs *weakMapRefs, value Value) {
	if wm.keys == nil {
		wm.keys = &weakMapKeys{}
		runtime.AddCleanup(wm, (*weakMapKeys).release, wm.keys)
	}
	keys := wm.keys
	refs.Lock()
	entry := refs.get(keys)
	exists := entry.keys != nil
	if exists {
		entry.value = value
		refs.put(entry)
	}
	refs.Unlock()
	if exists {
		return
	}
	// Only the goroutine of the runtime adds to this map, so the entry is not there yet.
	keys.Lock()
	idx := keys.add(refs)
	refs.Lock()
	refs.put(weakMapEntry{keys: keys, value: value, idx: idx})
	refs.Unlock()
	keys.Unlock()
	// Not to be released before the entry is there.
	runtime.KeepAlive(wm)
}

func (wm *weakMap) entry(refs *weakMapRefs) (entry weakMapEntry, exists bool) {
	if refs != nil && wm.keys != nil {
		refs.Lock()
		entry = refs.get(wm.keys)
		refs.Unlock()
	}
	return entry, entry.keys != nil
}

func (wm *weakMap) get(refs *weakMapRefs) Value {
	entry, _ := wm.entry(refs)
	return entry.value
}

func (wm *weakMap) has(refs *weakMapRefs) bool {
	_, exists := wm.entry(refs)
	return exists
}

func (wm *weakMap) remove(refs *weakMapRefs) bool {
	entry, exists := wm.entry(refs)
	if exists {
		wm.keys.Lock()
		wm.keys.keys[entry.idx] = weak.Pointer[weakMapRefs]{}
		refs.Lock()
		refs.remove(wm.keys)
		refs.Unlock()
		wm.keys.Unlock()
		runtime.KeepAlive(wm)
	}
	return exists
}

type weakMapObject struct {
	baseObject
	m weakMap
}

func (wmo *weakMapObject) init() {
	wmo.baseObject.init()
}

func (r *Runtime) weakMapProto_delete(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.delete called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	if wmo.m.remove(r.getWeakMapRefs(call.Argument(0), false)) {
		return valueTrue
	}
	return valueFalse
}

func (r *Runtime) weakMapProto_get(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.get called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	res := wmo.m.get(r.getWeakMapRefs(call.Argument(0), false))
	if res == nil {
		return _undefined
	}
	return res
}

func (r *Runtime) weakMapProto_getOrInsert(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.getOrInsert called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	refs := r.weakMapKeyRefs(call.Argument(0))
	if v := wmo.m.get(refs); v != nil {
		return v
	}
	value := call.Argument(1)
	wmo.m.set(refs, value)
	return value
}

func (r *Runtime) weakMapProto_getOrInsertComputed(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.getOrInsertComputed called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	key := call.Argument(0)
	refs := r.weakMapKeyRefs(key)
	callbackFn := r.toCallable(call.Argument(1))
	if v := wmo.m.get(refs); v != nil {
		return v
	}
	value := callbackFn(FunctionCall{This: _undefined, Arguments: []Value{key}})
	wmo.m.set(refs, value)
	return value
}

func (r *Runtime) weakMapProto_has(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.has called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	if wmo.m.has(r.getWeakMapRefs(call.Argument(0), false)) {
		return valueTrue
	}
	return valueFalse
}

func (r *Runtime) weakMapProto_set(call FunctionCall) Value {
	thisObj := r.toObject(call.This)
	wmo, ok := thisObj.self.(*weakMapObject)
	if !ok {
		panic(r.NewTypeError("Method WeakMap.prototype.set called on incompatible receiver %s", r.objectproto_toString(FunctionCall{This: thisObj})))
	}
	wmo.m.set(r.weakMapKeyRefs(call.Argument(0)), call.Argument(1))
	return call.This
}

// getWeakMapRefs returns the weakMapRefs of v, or nil if v cannot be held weakly
// (https://tc39.es/ecma262/#sec-canbeheldweakly) or, unless create is true, if v has never been used as a weak key.
func (r *Runtime) getWeakMapRefs(v Value, create bool) *weakMapRefs {
	switch v := v.(type) {
	case *Object:
		return v.getWeakMapRefs(create)
	case *Symbol:
		if !r.isRegisteredSymbol(v) {
			return v.getWeakMapRefs(create)
		}
	}
	return nil
}

func (r *Runtime) weakMapKeyRefs(key Value) *weakMapRefs {
	if refs := r.getWeakMapRefs(key, true); refs != nil {
		return refs
	}
	panic(r.NewTypeError("Invalid value used as weak map key: %s", key.String()))
}

func (r *Runtime) needNew(name string) *Object {
	return r.NewTypeError("Constructor %s requires 'new'", name)
}

func (r *Runtime) builtin_newWeakMap(args []Value, newTarget *Object) *Object {
	if newTarget == nil {
		panic(r.needNew("WeakMap"))
	}
	proto := r.getPrototypeFromCtor(newTarget, r.global.WeakMap, r.global.WeakMapPrototype)
	o := &Object{runtime: r}

	wmo := &weakMapObject{}
	wmo.class = classObject
	wmo.val = o
	wmo.extensible = true
	o.self = wmo
	wmo.prototype = proto
	wmo.init()
	if len(args) > 0 {
		if arg := args[0]; arg != nil && arg != _undefined && arg != _null {
			adder := wmo.getStr("set", nil)
			adderFn := toMethod(adder)
			if adderFn == nil {
				panic(r.NewTypeError("WeakMap.set in missing"))
			}
			iter := r.getIterator(arg, nil)
			i0 := valueInt(0)
			i1 := valueInt(1)
			if adder == r.global.weakMapAdder {
				iter.iterate(func(item Value) {
					itemObj := r.toObject(item)
					k := nilSafe(itemObj.self.getIdx(i0, nil))
					v := nilSafe(itemObj.self.getIdx(i1, nil))
					wmo.m.set(r.weakMapKeyRefs(k), v)
				})
			} else {
				iter.iterate(func(item Value) {
					itemObj := r.toObject(item)
					k := nilSafe(itemObj.self.getIdx(i0, nil))
					v := nilSafe(itemObj.self.getIdx(i1, nil))
					adderFn(FunctionCall{This: o, Arguments: []Value{k, v}})
				})
			}
		}
	}
	return o
}

func (r *Runtime) createWeakMapProto(val *Object) objectImpl {
	o := newBaseObjectObj(val, r.global.ObjectPrototype, classObject)

	o._putProp("constructor", r.getWeakMap(), true, false, true)
	r.global.weakMapAdder = r.newNativeFunc(r.weakMapProto_set, "set", 2)
	o._putProp("set", r.global.weakMapAdder, true, false, true)
	o._putProp("delete", r.newNativeFunc(r.weakMapProto_delete, "delete", 1), true, false, true)
	o._putProp("has", r.newNativeFunc(r.weakMapProto_has, "has", 1), true, false, true)
	o._putProp("get", r.newNativeFunc(r.weakMapProto_get, "get", 1), true, false, true)
	o._putProp("getOrInsert", r.newNativeFunc(r.weakMapProto_getOrInsert, "getOrInsert", 2), true, false, true)
	o._putProp("getOrInsertComputed", r.newNativeFunc(r.weakMapProto_getOrInsertComputed, "getOrInsertComputed", 2), true, false, true)

	o._putSym(SymToStringTag, valueProp(asciiString(classWeakMap), false, false, true))

	return o
}

func (r *Runtime) createWeakMap(val *Object) objectImpl {
	o := r.newNativeConstructOnly(val, r.builtin_newWeakMap, r.getWeakMapPrototype(), "WeakMap", 0)

	return o
}

func (r *Runtime) getWeakMapPrototype() *Object {
	ret := r.global.WeakMapPrototype
	if ret == nil {
		ret = &Object{runtime: r}
		r.global.WeakMapPrototype = ret
		ret.self = r.createWeakMapProto(ret)
	}
	return ret
}

func (r *Runtime) getWeakMap() *Object {
	ret := r.global.WeakMap
	if ret == nil {
		ret = &Object{runtime: r}
		r.global.WeakMap = ret
		ret.self = r.createWeakMap(ret)
	}
	return ret
}
