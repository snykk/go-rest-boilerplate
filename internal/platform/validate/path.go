package validate

import (
	"reflect"
	"strconv"
	"strings"
)

// jsonName returns the name encoding/json gives field through its tag, or "" when the tag names none or leaves
// the field out.
func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "-" {
		return ""
	}
	return name
}

// fieldPath returns the JSON path of the field of root that namespace leads to, such as "items[1].quantity".
// namespace holds the Go names and indexes from root to the field, without root's type, such as
// "Items[1].Quantity". A struct embedded without a JSON name adds nothing to the path. The path ends at the
// first map, since what follows holds a key that the client chose.
func fieldPath(root reflect.Value, namespace string) string {
	var path strings.Builder

	value := root
	for namespace != "" {
		value = pointedTo(value)

		switch value.Kind() {
		case reflect.Struct:
			var name string
			name, namespace = cutName(namespace)
			field, found := value.Type().FieldByName(name)
			if !found {
				return path.String()
			}
			value = value.FieldByIndex(field.Index)
			writeName(&path, field)

		case reflect.Slice, reflect.Array:
			var index string
			index, namespace, _ = strings.Cut(strings.TrimPrefix(namespace, "["), "]")
			namespace = strings.TrimPrefix(namespace, ".")
			i, err := strconv.Atoi(index)
			if err != nil || i < 0 || i >= value.Len() {
				return path.String()
			}
			value = value.Index(i)
			path.WriteString("[" + index + "]")

		default:
			return path.String()
		}
	}
	return path.String()
}

// pointedTo follows the pointers and interfaces of value to what they hold.
func pointedTo(value reflect.Value) reflect.Value {
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		value = value.Elem()
	}
	return value
}

// cutName splits namespace after its first field name. The rest starts with an index, with the next field name,
// or is empty.
func cutName(namespace string) (name, rest string) {
	end := strings.IndexAny(namespace, ".[")
	if end < 0 {
		return namespace, ""
	}
	return namespace[:end], strings.TrimPrefix(namespace[end:], ".")
}

// writeName adds field's JSON name to path, or its Go name when it has none.
func writeName(path *strings.Builder, field reflect.StructField) {
	name := jsonName(field)
	if name == "" {
		if field.Anonymous {
			return
		}
		name = field.Name
	}

	if path.Len() > 0 {
		path.WriteByte('.')
	}
	path.WriteString(name)
}
