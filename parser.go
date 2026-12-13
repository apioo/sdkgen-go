package sdkgen

import (
	"bytes"
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type Parser struct {
	BaseUrl string
}

func (parser *Parser) Url(path string, parameters map[string]interface{}) string {
	return parser.BaseUrl + "/" + parser.SubstituteParameters(path, parameters)
}

func (parser *Parser) Parse(data string, model *interface{}) error {
	err := json.Unmarshal([]byte(data), &model)
	if err != nil {
		return err
	}
	return nil
}

func (parser *Parser) Query(parameters map[string]interface{}) url.Values {
	return parser.QueryWithStruct(parameters, []string{})
}

func (parser *Parser) QueryWithStruct(parameters map[string]interface{}, structNames []string) url.Values {
	var result = url.Values{}
	for name, value := range parameters {
		value = dereference(value)
		// an empty string is skipped, this is the way to omit an optional query argument
		if value == nil || value == "" {
			continue
		}

		if parser.Contains(structNames, name) {
			var properties map[string]interface{}
			data, _ := json.Marshal(value)
			// keep numbers as they are, otherwise large values are formatted in scientific notation
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.UseNumber()
			decoder.Decode(&properties)

			var values = parser.QueryWithStruct(properties, []string{})
			for nestedName, nestedValue := range values {
				for _, v := range nestedValue {
					result.Add(nestedName, v)
				}
			}
		} else {
			result.Add(name, ToString(value))
		}
	}

	return result
}

func (parser *Parser) Contains(haystack []string, needle string) bool {
	for _, value := range haystack {
		if value == needle {
			return true
		}
	}

	return false
}

func (parser *Parser) SubstituteParameters(path string, parameters map[string]interface{}) string {
	var parts = strings.Split(path, "/")
	var result []string

	for _, part := range parts {
		if part == "" {
			continue
		}

		var name string
		if strings.HasPrefix(part, ":") {
			name = part[1:]
		} else if strings.HasPrefix(part, "$") {
			var pos = strings.Index(part, "<")
			if pos != -1 {
				name = part[1:pos]
			} else {
				name = part[1:]
			}
		} else if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			name = part[1 : len(part)-1]
		}

		value, ok := parameters[name]
		if ok {
			part = url.PathEscape(ToString(value))
		}

		result = append(result, part)
	}

	return strings.Join(result, "/")
}

func ToString(value interface{}) string {
	value = dereference(value)
	if value == nil {
		return ""
	}

	if number, ok := value.(json.Number); ok {
		return number.String()
	}

	var reflected = reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Slice, reflect.Array:
		var entries []string
		for i := 0; i < reflected.Len(); i++ {
			entries = append(entries, ToString(reflected.Index(i).Interface()))
		}

		return strings.Join(entries, ",")
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(reflected.Uint(), 10)
	}

	if reflect.TypeOf(value).Name() == "string" {
		return value.(string)
	} else if reflect.TypeOf(value).Name() == "float32" || reflect.TypeOf(value).Name() == "float64" {
		return strconv.FormatFloat(reflected.Float(), 'f', -1, reflected.Type().Bits())
	} else if reflect.TypeOf(value).Name() == "int" {
		return strconv.FormatInt(int64(value.(int)), 10)
	} else if reflect.TypeOf(value).Name() == "int8" {
		return strconv.FormatInt(int64(value.(int8)), 10)
	} else if reflect.TypeOf(value).Name() == "int16" {
		return strconv.FormatInt(int64(value.(int16)), 10)
	} else if reflect.TypeOf(value).Name() == "int32" {
		return strconv.FormatInt(int64(value.(int32)), 10)
	} else if reflect.TypeOf(value).Name() == "int64" {
		return strconv.FormatInt(value.(int64), 10)
	} else if reflect.TypeOf(value).Name() == "bool" {
		if value.(bool) {
			return "1"
		} else {
			return "0"
		}
	} else if reflect.TypeOf(value).Name() == "Time" {
		var dateTime = value.(time.Time)
		if dateTime.Year() == 1970 && dateTime.Month() == 1 && dateTime.Day() == 1 {
			return dateTime.Format(time.TimeOnly)
		} else if dateTime.Hour() == 0 && dateTime.Minute() == 0 && dateTime.Second() == 0 {
			return dateTime.Format(time.DateOnly)
		} else {
			return dateTime.Format(time.RFC3339)
		}
	} else {
		return ""
	}
}

// dereference returns the value behind a pointer, nil in case there is no value
func dereference(value interface{}) interface{} {
	var reflected = reflect.ValueOf(value)
	for reflected.Kind() == reflect.Ptr {
		if reflected.IsNil() {
			return nil
		}

		reflected = reflected.Elem()
	}

	if !reflected.IsValid() || ((reflected.Kind() == reflect.Slice || reflected.Kind() == reflect.Map) && reflected.IsNil()) {
		return nil
	}

	return reflected.Interface()
}

func NewParser(baseUrl string) *Parser {
	return &Parser{
		BaseUrl: strings.TrimRight(baseUrl, "/"),
	}
}
