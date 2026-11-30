// Package toolschema MCP 工具入参 schema 放宽与解码。
package toolschema

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

// LenientFor 由 Go 结构体推断入参 schema，并放开 additionalProperties / required。
func LenientFor[In any]() *jsonschema.Schema {
	rt := reflect.TypeFor[In]()
	if rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	schema, err := jsonschema.ForType(rt, &jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Errorf("推断 %s 入参 schema 失败: %w", rt, err))
	}
	Relax(schema)
	return schema
}

// Relax 递归去掉「多余字段即报错」与「必填」限制。
func Relax(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.Required = nil
	s.AdditionalProperties = nil
	for _, p := range s.Properties {
		Relax(p)
	}
	Relax(s.Items)
	for _, sub := range s.ItemsArray {
		Relax(sub)
	}
	for _, sub := range s.PrefixItems {
		Relax(sub)
	}
	for _, sub := range s.AnyOf {
		Relax(sub)
	}
	for _, sub := range s.AllOf {
		Relax(sub)
	}
	for _, sub := range s.OneOf {
		Relax(sub)
	}
	Relax(s.Not)
}

// DecodeArgs 解析入参；失败返回中文可读错误。
func DecodeArgs[In any](raw json.RawMessage, in *In) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, in); err != nil {
		return fmt.Errorf("入参格式不正确（请对照工具参数的 JSON 类型提交）：%v", err)
	}
	return nil
}
