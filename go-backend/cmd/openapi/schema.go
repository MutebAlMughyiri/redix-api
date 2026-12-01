// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"maps"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// A Go type as the OpenAPI schema it is written as: a struct's fields, an enum's names, and the components they are named by
// (redix-api #148).

func dereference(t types.Type) types.Type {
	if pointer, isPointer := types.Unalias(t).(*types.Pointer); isPointer {
		return pointer.Elem()
	}
	return t
}

// special are the types whose JSON is not their fields.
var special = map[string]map[string]any{
	"uuid.UUID":       {"type": "string", "format": "uuid"},
	"fixed.Number":    {"type": "number", "description": "A figure kept to four decimals."},
	"fixed.Total":     {"type": "number", "description": "A sum kept to four decimals."},
	"fixed.Written":   {"type": "number", "description": "A figure as it was written."},
	"moment.Moment":   {"type": "string", "format": "date-time"},
	"moment.Date":     {"type": "string", "format": "date"},
	"time.Time":       {"type": "string", "format": "date-time"},
	"json.RawMessage": {},
}

// schema is a type's JSON Schema, as encoding/json writes it.
func (g *generator) schema(t types.Type) map[string]any {
	switch t := types.Unalias(t).(type) {
	case *types.Pointer:
		return g.schema(t.Elem())
	case *types.Named:
		return g.named(t)
	case *types.Basic:
		switch {
		case t.Info()&types.IsString != 0:
			return map[string]any{"type": "string"}
		case t.Info()&types.IsBoolean != 0:
			return map[string]any{"type": "boolean"}
		case t.Info()&types.IsInteger != 0:
			return map[string]any{"type": "integer"}
		case t.Info()&types.IsFloat != 0:
			return map[string]any{"type": "number"}
		}
	case *types.Slice:
		if basic, isBasic := t.Elem().(*types.Basic); isBasic && basic.Kind() == types.Byte {
			return map[string]any{"type": "string", "format": "byte"}
		}
		return map[string]any{"type": "array", "items": g.schema(t.Elem())}
	case *types.Array:
		return map[string]any{"type": "array", "items": g.schema(t.Elem())}
	case *types.Map:
		return map[string]any{"type": "object", "additionalProperties": g.schema(t.Elem())}
	case *types.Struct:
		return g.object(t)
	}
	return map[string]any{}
}

// named is a named type's schema: one that writes itself with the MarshalJSON of a special type, such as fixed.Typed with fixed.Number's, what
// that type writes; an enum, which writes itself by its name, a string of its names; a struct a component of its own, named as Go names it;
// anything else what it is made of.
func (g *generator) named(t *types.Named) map[string]any {
	name := types.TypeString(t, func(p *types.Package) string { return p.Name() })
	if known, isSpecial := special[name]; isSpecial {
		return known
	}
	if method, _, _ := types.LookupFieldOrMethod(t, true, t.Obj().Pkg(), "MarshalJSON"); method != nil {
		if owner, isSpecial := special[strings.TrimSuffix(nameOf(method.(*types.Func)), ".MarshalJSON")]; isSpecial {
			return owner
		}
		schema := map[string]any{"type": "string"}
		if names := g.enumOf(method.(*types.Func)); len(names) > 0 {
			schema["enum"] = names
		}
		return schema
	}
	structure, isStruct := t.Underlying().(*types.Struct)
	if !isStruct {
		return g.schema(t.Underlying())
	}
	key := componentName.ReplaceAllString(name, "_")
	if _, made := g.schemas[key]; !made {
		g.schemas[key] = map[string]any{}
		g.schemas[key] = g.object(structure)
	}
	return map[string]any{"$ref": "#/components/schemas/" + key}
}

var componentName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// enumOf is the names an enum's MarshalJSON writes it by: the web.Enum it writes with, such as accountTypes.
func (g *generator) enumOf(marshal *types.Func) []string {
	code, declared := g.functions[marshal.FullName()]
	if !declared {
		return nil
	}
	var names []string
	ast.Inspect(code.declaration.Body, func(node ast.Node) bool {
		ident, isIdent := node.(*ast.Ident)
		if !isIdent || names != nil {
			return names == nil
		}
		variable, isVariable := code.pkg.TypesInfo.Uses[ident].(*types.Var)
		if literal, isLiteral := g.values[variable].(*ast.CompositeLit); isVariable && isLiteral {
			for _, element := range literal.Elts {
				if value := code.pkg.TypesInfo.Types[element].Value; value != nil && value.Kind() == constant.String {
					names = append(names, constant.StringVal(value))
				}
			}
		}
		return true
	})
	return names
}

// object is a struct as encoding/json writes it: each exported field by its JSON name, required unless omitempty or omitzero, as web.Read
// requires it; an embedded struct's fields as its own.
func (g *generator) object(structure *types.Struct) map[string]any {
	properties := map[string]any{}
	var required []string
	for i := range structure.NumFields() {
		field := structure.Field(i)
		name, options, _ := strings.Cut(reflect.StructTag(structure.Tag(i)).Get("json"), ",")
		if name == "-" {
			continue
		}
		if inner, isStruct := dereference(field.Type()).Underlying().(*types.Struct); field.Embedded() && name == "" && isStruct {
			embedded := g.object(inner)
			maps.Copy(properties, embedded["properties"].(map[string]any))
			required = append(required, embedded["required"].([]string)...)
			continue
		}
		if !field.Exported() {
			continue
		}
		if name == "" {
			name = field.Name()
		}
		properties[name] = g.schema(field.Type())
		if !strings.Contains(options, "omitempty") && !strings.Contains(options, "omitzero") {
			required = append(required, name)
		}
	}
	sort.Strings(required)
	return map[string]any{"type": "object", "properties": properties, "required": required}
}
