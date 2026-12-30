package compiler

import "strings"

func JavaRequestMappingName(methodName string) string {
	switch methodName {
	case "get":
		return "GetMapping"
	case "post":
		return "PostMapping"
	case "put":
		return "PutMapping"
	case "delete":
		return "DeleteMapping"
	default:
		return ""
	}
}

func JavaTypeName(name string) string {
	switch name {
	case "Int8":
		return "byte"
	case "Int16":
		return "short"
	case "Int", "Int32":
		return "int"
	case "Int64":
		return "long"
	case "Bool":
		return "boolean"
	case "Float", "Float32":
		return "float"
	case "Double", "Float64":
		return "double"
	case "Ordering", "FieldMask":
		return "String"
	case "Object":
		return "org.mojolang.mojo.core.Object"
	default:
		return name
	}
}

// Java generics require boxed types, including repeated revision numbers in Feign clients.
func javaTypeArgument(name string) string {
	t := JavaTypeName(name)
	switch t {
	case "byte":
		return "Byte"
	case "short":
		return "Short"
	case "int":
		return "Integer"
	case "long":
		return "Long"
	case "boolean":
		return "Boolean"
	case "float":
		return "Float"
	case "double":
		return "Double"
	}
	return t
}

func JavaGRpcTypeName(name string) string {
	switch name {
	case "Int8":
		return "byte"
	case "Int16":
		return "short"
	case "Int", "Int32":
		return "int"
	case "Int64":
		return "long"
	case "Bool":
		return "boolean"
	case "Float", "Float32":
		return "float"
	case "Double", "Float64":
		return "double"
	case "Object":
		return "org.mojolang.mojo.core.Object"
	default:
		return name
	}
}

func JavaHttp2GRpcConvert(name string) string {
	switch name {
	case "FieldMask":
		return "FieldMasks.fromString"
	case "Ordering":
		return "Orderings.fromString"
	}
	return ""
}

func JavaGRpc2HttpConvert(name string) string {
	switch name {
	case "FieldMask":
		return "FieldMasks.toString"
	case "Ordering":
		return "Orderings.toString"
	}
	return ""
}

func JavaNeedConvert(name string) bool {
	switch name {
	case "FieldMask", "Ordering":
		return true
	}
	return false
}

func GetJavaPackageName(org string, name string) string {
	segments := strings.Split(org, ".")
	reverse := func(s []string) {
		for i := 0; i < len(s)/2; i++ {
			j := len(s) - i - 1
			s[i], s[j] = s[j], s[i]
		}
	}
	reverse(segments)
	return strings.Join(segments, ".") + "." + name
}
