package vm

import "bytes"

type Object struct {
	class  Class
	fields map[string]Value
	native any
}

func (o *Object) GetClass() Class {
	return o.class
}

func (o *Object) GetField(name string) Value {
	if o.fields == nil {
		return NewNilValue()
	}
	v, ok := o.fields[name]
	if !ok || v == nil {
		return NewNilValue()
	}
	return v
}

func (o *Object) SetField(name string, v Value) {
	if o.fields == nil {
		o.fields = make(map[string]Value)
	}
	if v == nil {
		v = NewNilValue()
	}
	o.fields[name] = v
}

func (o *Object) GetNative() any {
	return o.native
}

func (o *Object) SetNative(v any) {
	o.native = v
}

func (o *Object) HasMethod(name string) bool {
	return o.class.GetMethod(name) != nil
}

func (o *Object) String() string {
	buff := bytes.Buffer{}
	buff.WriteString("Object[")
	buff.WriteString(o.class.String())
	buff.WriteString("]")
	return buff.String()
}

func NewObject(name string) (*Object, error) {
	return GetVirtualMachine().NewObject(name)
}

func NewObjectFromClass(class Class) *Object {
	return &Object{
		class:  class,
		fields: make(map[string]Value),
	}
}
