// © 2025 Sharon Aicler (saichler@gmail.com)
//
// Layer 8 Ecosystem is licensed under the Apache License, Version 2.0.
// You may obtain a copy of the License at:
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package flatten turns a struct, with its nested structs, into flat columns
// addressed by dot paths such as "deviceInfo.hostname".
package flatten

import (
	"reflect"
	"strings"

	l8strings "github.com/saichler/l8utils/go/utils/strings"
)

// MaxDepth bounds how deep Columns follows nested structs.
const MaxDepth = 5

// Column is one leaf of a flattened struct: a primitive field, or a list or
// map of primitives, reached through nested structs.
type Column struct {
	// Path is the dot path with each name starting lowercase, e.g. "deviceInfo.hostname".
	Path string
	// Fields are the Go field names along the path, e.g. DeviceInfo, Hostname.
	Fields []string
}

// Columns returns the leaf columns of a struct type (or a pointer to one), in
// field declaration order. Nested structs and pointers to structs are followed;
// lists and maps of structs, interfaces and unexported fields are left out.
func Columns(t reflect.Type) []*Column {
	var columns []*Column
	collect(structType(t), "", nil, 0, map[reflect.Type]bool{}, &columns)
	return columns
}

func collect(t reflect.Type, prefix string, fields []string, depth int, onPath map[reflect.Type]bool, columns *[]*Column) {
	if t == nil || depth >= MaxDepth || onPath[t] {
		return
	}
	onPath[t] = true
	defer delete(onPath, t)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		path := lowerFirst(f.Name)
		if prefix != "" {
			path = prefix + "." + path
		}
		goPath := append(append([]string{}, fields...), f.Name)
		if st := structType(f.Type); st != nil {
			collect(st, path, goPath, depth+1, onPath, columns)
			continue
		}
		if isLeaf(f.Type) {
			*columns = append(*columns, &Column{Path: path, Fields: goPath})
		}
	}
}

// Resolve finds a dot path in a struct type, ignoring case
// ("deviceinfo.hostname" finds DeviceInfo.Hostname). It returns nil when
// the path does not end at a leaf.
func Resolve(t reflect.Type, path string) *Column {
	current := structType(t)
	var fields, names []string
	parts := strings.Split(strings.TrimSpace(path), ".")
	for i, part := range parts {
		if current == nil {
			return nil
		}
		f, ok := fieldOf(current, part)
		if !ok {
			return nil
		}
		fields = append(fields, f.Name)
		names = append(names, lowerFirst(f.Name))
		last := i == len(parts)-1
		if st := structType(f.Type); st != nil {
			if last {
				return nil
			}
			current = st
			continue
		}
		if !last || !isLeaf(f.Type) {
			return nil
		}
		return &Column{Path: strings.Join(names, "."), Fields: fields}
	}
	return nil
}

// Value returns a column's value in a struct instance; false when a nil
// object on the way means there is no value.
func Value(any interface{}, col *Column) (reflect.Value, bool) {
	v := reflect.ValueOf(any)
	for _, name := range col.Fields {
		for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}
		v = v.FieldByName(name)
		if !v.IsValid() {
			return reflect.Value{}, false
		}
	}
	return v, true
}

// String returns a leaf value as text; a list or map of primitives becomes
// one string ([a,b] and [k=v,...]); an empty list, map or nil is "".
func String(v reflect.Value) string {
	if !v.IsValid() {
		return ""
	}
	switch v.Kind() {
	case reflect.Slice, reflect.Map:
		if v.Len() == 0 {
			return ""
		}
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return ""
		}
	}
	return l8strings.New().ToString(v)
}

// Flatten returns every leaf of a struct instance as path -> text.
func Flatten(any interface{}) map[string]string {
	result := map[string]string{}
	if any == nil {
		return result
	}
	for _, col := range Columns(reflect.TypeOf(any)) {
		if v, ok := Value(any, col); ok {
			result[col.Path] = String(v)
		} else {
			result[col.Path] = ""
		}
	}
	return result
}

// structType is t's struct type, through one pointer; nil if t is not one.
func structType(t reflect.Type) reflect.Type {
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		return t
	}
	return nil
}

// isLeaf: a primitive, or a list or map of primitives.
func isLeaf(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return isPrimitive(t.Elem())
	case reflect.Map:
		return isPrimitive(t.Key()) && isPrimitive(t.Elem())
	}
	return isPrimitive(t)
}

func isPrimitive(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

func fieldOf(t reflect.Type, name string) (reflect.StructField, bool) {
	if f, ok := t.FieldByName(name); ok && f.PkgPath == "" {
		return f, true
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath == "" && strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
