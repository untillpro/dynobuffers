/*
 * Copyright (c) 2018-present unTill Pro, Ltd. and Contributors
 *
 * This source code is licensed under the MIT license found in the
 * LICENSE file in the root directory of this source tree.
 */

package dynobuffers

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"
)

func TestEncodeNumericBoundaries(t *testing.T) {
	for _, tc := range []struct {
		ft   FieldType
		in   interface{}
		want interface{}
	}{
		{FieldTypeByte, -1, nil},
		{FieldTypeByte, 0, byte(0)},
		{FieldTypeByte, 255, byte(255)},
		{FieldTypeByte, 256, nil},
		{FieldTypeInt16, math.MinInt16 - 1, nil},
		{FieldTypeInt16, math.MinInt16, int16(math.MinInt16)},
		{FieldTypeInt16, math.MaxInt16, int16(math.MaxInt16)},
		{FieldTypeInt16, math.MaxInt16 + 1, nil},
		{FieldTypeInt32, math.MinInt32, int32(math.MinInt32)},
		{FieldTypeInt32, math.MaxInt32, int32(math.MaxInt32)},
		{FieldTypeBool, 1, nil},
		{FieldTypeBool, float64(0), nil},
		{FieldTypeByte, float64(0), byte(0)},
		{FieldTypeInt16, float64(0), int16(0)},
		{FieldTypeInt32, float64(0), int32(0)},
		{FieldTypeInt64, float64(0), int64(0)},
		{FieldTypeFloat32, float64(0), float32(0)},
		{FieldTypeFloat64, float64(0), float64(0)},
	} {
		t.Run(fmt.Sprintf("%s/%T(%v)", fieldTypesNamesMap[tc.ft], tc.in, tc.in), func(t *testing.T) {
			s := NewScheme().AddField("v", tc.ft, false)
			b := NewBuffer(s)
			defer b.Release()
			b.Set("v", tc.in)
			data, err := b.ToBytes()
			if tc.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			result := ReadBuffer(data, s)
			defer result.Release()
			require.Equal(t, tc.want, result.Get("v"))
		})
	}
}

func TestFloat64ZeroDoesNotFitBool(t *testing.T) {
	require.False(t, IsFloat64ValueFitsIntoField(&Field{Ft: FieldTypeBool}, 0))
}

func TestBasicUsage(t *testing.T) {
	require := require.New(t)
	// Yaml representation of scheme
	var schemeYaml = `
name: string
price: float32
quantity: int32
weight: int64
`

	var s *Scheme
	var err error

	// Creating Scheme from yaml representation
	{
		s, err = YamlToScheme(schemeYaml)
		require.NoError(err)
	}

	var b *Buffer
	var bytes []byte

	// Create new buffer from scheme
	{
		b = NewBuffer(s)
		b.Set("name", "cola")
		// We may NOT get it back yet
		require.Panics(func() { require.Equal("cola", b.Get("name").(string)) })
		b.Set("price", float32(0.123))
		b.Set("quantity", int32(42))
		b.Set("unknownField", "some value") // Nothing happens here, nothing will be written to buffer
		bytes, err = b.ToBytes()
		require.NoError(err)
		bytes = copyBytes(bytes) // ToBytes() result will be obsolete after .Release() so need to copy
		b.Release()
	}

	// Create from bytes
	{
		b = ReadBuffer(bytes, s)
		// Now we can Get fields
		require.Equal("cola", b.Get("name").(string))
		require.Equal(float32(0.123), b.Get("price"))
		require.Equal(int32(42), b.Get("quantity"))
		// `unknownField` is set but does not exist in scheme, so it is not written
		require.Nil(b.Get("unknownField"))
		// `weight` field exists but not set
		require.Nil(b.Get("weight"))
	}

	// Modify values
	{
		b.Set("price", float32(0.124))
		b.Set("name", nil) // set to nil means `unset`
		require.NoError(b.CommitChanges())
		require.Nil(b.Get("name"))
		require.Equal(float32(0.124), b.Get("price").(float32))
		require.Equal(int32(42), b.Get("quantity").(int32))
	}

	// set untyped int value
	{
		b.Set("quantity", 45)
		require.NoError(b.CommitChanges())
		actual := b.Get("quantity")
		require.Equal(int32(45), actual.(int32))
	}

	// Use typed getter
	{
		_, ok := b.GetInt32("unknownField")
		require.False(ok)
	}

	b.Release()

	// Check HasValue
	{
		b = NewBuffer(s)
		b.Set("price", float32(0.123))
		b.Set("quantity", nil)
		require.NoError(b.CommitChanges())
		require.True(b.HasValue("price"))
		require.False(b.HasValue("quantity")) // set to nil
		require.False(b.HasValue("name"))     // not set
		require.False(b.HasValue("unknownField"))
	}

	// Set string field to non-string -> error
	{
		b.Set("name", 123)
		bytes, err = b.ToBytes()
		require.Error(err)
		require.Nil(bytes)
		require.Error(b.CommitChanges())
	}

	// nil Scheme provided -> panic
	{
		require.Panics(func() { NewBuffer(nil) })
		require.Panics(func() { ReadBuffer([]byte{}, nil) })
	}
	b.Release()
	require.Zero(GetObjectsInUse())
}

var schemeStr = `
name: string
price: float32
quantity: int32
`

var schemeStrNew = `
name: string
price: float32
quantity: int32
newField: int64
`

var schemeMandatory = `
name: string
Price: float32
`

var allTypesYaml = `
smallint: int16
int: int32
long: int64
float: float32
double: float64
string: string
boolTrue: bool
boolFalse: bool
byte: byte
`

var arraysAllTypesYaml = `
smallints..: int16
ints..: int32
longs..: int64
floats..: float32
doubles..: float64
strings..: string
boolTrues..: bool
boolFalses..: bool
bytes..: byte
bytesBase64..: byte
intsObj..:
  Int: int32
`

func TestWriteNewReadOld(t *testing.T) {
	require := require.New(t)
	schemeNew, err := YamlToScheme(schemeStrNew)
	require.NoError(err)
	b := NewBuffer(schemeNew)
	b.Set("name", "cola")
	b.Set("price", float32(0.123))
	b.Set("quantity", int32(42))
	b.Set("newField", int64(1))
	bytesNew, err := b.ToBytes()
	require.NoError(err)

	schemeOld, err := YamlToScheme(schemeStr)
	require.NoError(err)
	b1 := ReadBuffer(bytesNew, schemeOld)

	require.Equal("cola", b1.Get("name"))
	require.Equal(float32(0.123), b1.Get("price"))
	require.Equal(int32(42), b1.Get("quantity"))
	require.Nil(b1.Get("newField"))
	b.Release()
	b1.Release()
	require.Zero(GetObjectsInUse())
}

func TestWriteOldReadNew(t *testing.T) {
	require := require.New(t)
	schemeOld, err := YamlToScheme(schemeStr)
	require.NoError(err)
	b := NewBuffer(schemeOld)
	b.Set("name", "cola")
	b.Set("price", float32(0.123))
	b.Set("quantity", int32(42))
	bytesOld, err := b.ToBytes()
	require.NoError(err)

	schemeNew, err := YamlToScheme(schemeStrNew)
	require.NoError(err)
	b1 := ReadBuffer(bytesOld, schemeNew)

	require.Equal("cola", b1.Get("name"))
	require.Equal(float32(0.123), b1.Get("price"))
	require.Equal(int32(42), b1.Get("quantity"))
	require.Nil(b1.Get("newField"))
	b.Release()
	b1.Release()
	require.Zero(GetObjectsInUse())
}

func testFieldValues(t *testing.T, b *Buffer, values ...interface{}) {
	require := require.New(t)
	for i, f := range b.Scheme.Fields {
		if f.Ft != FieldTypeObject {
			require.Equal(values[i], b.Get(f.Name), f.Name)
			require.Equal(values[i], b.GetByField(f), f.Name)
		}
		if values[i] != nil {
			require.True(b.HasValue(f.Name), f.Name)
		} else {
			require.False(b.HasValue(f.Name), f.Name)
		}
		if f.IsArray {
			if f.Ft == FieldTypeObject {
				nestedArr := b.Get(f.Name).(*ObjectArray)
				valuesNesteds := values[i].([]interface{})
				require.Len(valuesNesteds, nestedArr.Len)
				require.Equal(nestedArr.Buffer, nestedArr.Value()) // cover
				elementsAmount := 0
				// test using iterator
				for nestedArr.Next() {
					valuesNested := valuesNesteds[elementsAmount].([]interface{})
					testFieldValues(t, nestedArr.Buffer, valuesNested...)
					elementsAmount++
				}
				require.Equal(nestedArr.Len, elementsAmount)
			} else {
				require.Equal(values[i], b.Get(f.Name))
				switch f.Ft {
				case FieldTypeInt16:
					arr := b.GetInt16Array(f.Name)
					actualArr := []int16{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeInt32:
					arr := b.GetInt32Array(f.Name)
					actualArr := []int32{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeInt64:
					arr := b.GetInt64Array(f.Name)
					actualArr := []int64{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeFloat32:
					arr := b.GetFloat32Array(f.Name)
					actualArr := []float32{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeFloat64:
					arr := b.GetFloat64Array(f.Name)
					actualArr := []float64{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeBool:
					arr := b.GetBoolArray(f.Name)
					actualArr := []bool{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeString:
					arr := b.GetStringArray(f.Name)
					actualArr := []string{}
					for i := 0; i < arr.Len(); i++ {
						actualArr = append(actualArr, arr.At(i))
					}
					require.Equal(values[i], actualArr)
					require.Panics(func() { arr.At(-1) })
					require.Panics(func() { arr.At(arr.Len()) })
				case FieldTypeByte:
					arr := b.GetByteArray(f.Name)
					require.Equal(values[i], arr.Bytes())
				}
			}
		} else {
			// not array
			var okGlobal bool
			switch f.Ft {
			case FieldTypeBool:
				actual, ok := b.GetBool(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeByte:
				actual, ok := b.GetByte(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeFloat64:
				actual, ok := b.GetFloat64(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeFloat32:
				actual, ok := b.GetFloat32(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeInt16:
				actual, ok := b.GetInt16(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeInt32:
				actual, ok := b.GetInt32(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeInt64:
				actual, ok := b.GetInt64(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeString:
				actual, ok := b.GetString(f.Name)
				okGlobal = ok
				if values[i] != nil {
					require.Equal(values[i], actual, f.Name)
				}
			case FieldTypeObject:
				nested := b.Get(f.Name)
				okGlobal = values[i] != nil
				if values[i] != nil {
					testFieldValues(t, nested.(*Buffer), values[i].([]interface{})...)
				}
			}
			if values[i] == nil {
				require.False(okGlobal, f.Name)
			} else {
				require.True(okGlobal, f.Name)
			}
		}
	}
}

func TestToJSONBasic(t *testing.T) {
	require := require.New(t)
	scheme, err := YamlToScheme(schemeStr)
	require.NoError(err)

	b := NewBuffer(scheme)
	actual := map[string]interface{}{}
	jsonBytes := b.ToJSON()
	json.Unmarshal(jsonBytes, &actual)
	require.Empty(actual)

	// basic test
	b.Set("name", "cola")
	b.Set("price", float32(0.123))
	b.Set("quantity", int32(42))
	jsonBytes = b.ToJSON()
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 3)
	require.Equal("cola", actual["name"])
	require.Equal(float64(0.123), actual["price"])
	require.Equal(float64(42), actual["quantity"])

	// unmodified
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()

	b = ReadBuffer(bytes, scheme)
	jsonBytes = b.ToJSON()
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 3)
	require.Equal("cola", actual["name"])
	require.Equal(float64(0.123), actual["price"])
	require.Equal(float64(42), actual["quantity"])
	b.Release()

	// test field initially not set
	b = NewBuffer(scheme)
	b.Set("name", "cola")
	b.Set("quantity", int32(42))
	jsonBytes = b.ToJSON()
	actual = map[string]interface{}{}
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 2, actual)
	require.Equal("cola", actual["name"])
	require.Equal(float64(42), actual["quantity"])

	// test field not set after ReadBuffer
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()

	b = ReadBuffer(bytes, scheme)
	jsonBytes = b.ToJSON()
	actual = map[string]interface{}{}
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 2)
	require.Equal("cola", actual["name"])
	require.Equal(float64(42), actual["quantity"])

	// test unset field
	b.Set("quantity", nil)
	jsonBytes = b.ToJSON()
	actual = map[string]interface{}{}
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 1)
	require.Equal("cola", actual["name"])

	// test read bytes with an unset field
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()

	b = ReadBuffer(bytes, scheme)
	jsonBytes = b.ToJSON()
	actual = map[string]interface{}{}
	json.Unmarshal(jsonBytes, &actual)
	require.Len(actual, 1)
	require.Equal("cola", actual["name"])
	b.Release()

	require.Zero(GetObjectsInUse())
}

func TestToJSONMapBasic(t *testing.T) {
	require := require.New(t)
	scheme, err := YamlToScheme(schemeStr)
	require.NoError(err)

	b := NewBuffer(scheme)
	dest := b.ToJSONMap()
	require.Empty(dest)

	// basic test
	b.Set("name", "cola")
	b.Set("price", float32(0.123))
	b.Set("quantity", int32(42))
	dest = b.ToJSONMap()
	require.Len(dest, 3)
	require.Equal("cola", dest["name"])
	require.Equal(float32(0.123), dest["price"])
	require.Equal(int32(42), dest["quantity"])

	// unmodified
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, scheme)
	dest = b.ToJSONMap()
	require.Len(dest, 3)
	require.Equal("cola", dest["name"])
	require.Equal(float32(0.123), dest["price"])
	require.Equal(int32(42), dest["quantity"])
	b.Release()

	// test field initially not set
	b = NewBuffer(scheme)
	b.Set("name", "cola")
	b.Set("quantity", int32(42))
	dest = b.ToJSONMap()
	require.Len(dest, 2)
	require.Equal("cola", dest["name"])
	require.Equal(int32(42), dest["quantity"])

	// test field not set on ReadBuffer
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, scheme)

	dest = b.ToJSONMap()
	require.Len(dest, 2)
	require.Equal("cola", dest["name"])
	require.Equal(int32(42), dest["quantity"])

	// test unset field
	b.Set("quantity", nil)
	dest = b.ToJSONMap()
	require.Len(dest, 1)
	require.Equal("cola", dest["name"])

	// test read bytes with an unset field
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, scheme)
	dest = b.ToJSONMap()
	require.Len(dest, 1)
	require.Equal("cola", dest["name"])
	b.Release()

	require.Zero(GetObjectsInUse())
}

func TestApplyJSONArrays(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(arraysAllTypesYaml)
	require.NoError(err)
	b := NewBuffer(s)
	allFields := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		allFields = append(allFields, f.Name)
	}

	// errors
	wrongs := []struct {
		json        string
		shouldBeNil bool
	}{
		// wrong types -> error (arrays expected)
		{json: `{"strings": 42}`},
		{json: `{"longs": "str"}`},
		{json: `{"smallints": "str"}`},
		{json: `{"ints": "str"}`},
		{json: `{"floats": "str"}`},
		{json: `{"doubles": "str"}`},
		{json: `{"bytes": "str"}`, shouldBeNil: true}, // failed to decode as base64
		{json: `{"boolTrues": "str"}`},
		{json: `{"intsObj": 42}`},
		{json: `{"unknown": 42}`, shouldBeNil: true},
		{json: `{"strings": wrong}`, shouldBeNil: true},
		{json: `{"longs": wrong}`, shouldBeNil: true},
		{json: `{"smallints": wrong}`, shouldBeNil: true},
		{json: `{"ints": wrong}`, shouldBeNil: true},
		{json: `{"floats": wrong}`, shouldBeNil: true},
		{json: `{"doubles": wrong}`, shouldBeNil: true},
		{json: `{"bytes": wrong}`, shouldBeNil: true},
		{json: `{"boolTrues": wrong}`, shouldBeNil: true},
		{json: `{"intsObj": wrong}`, shouldBeNil: true},
		{json: `{"smallints": [wrong]}`, shouldBeNil: true},
		{json: `{"ints": [wrong]}`, shouldBeNil: true},
		{json: `{"longs": [wrong]}`, shouldBeNil: true},
		{json: `{"floats": [wrong]}`, shouldBeNil: true},
		{json: `{"doubles": [wrong]}`, shouldBeNil: true},
		{json: `{"strings": [wrong]}`, shouldBeNil: true},
		{json: `{"boolTrues": [wrong]}`, shouldBeNil: true},
		{json: `{"intObjs": [wrong]}`, shouldBeNil: true},
		// non-base64 is provided for byte array -> error
		{json: `{"bytes": "wrong base64"}`, shouldBeNil: true},
		{json: `{"bytes": [1]}`, shouldBeNil: true},
		// failed to decode nested array -> error
		{json: `{"intObjs": [{"int":wrong}]}`, shouldBeNil: true},
		{json: `{"intObjs": [{"int":"str"}]}`, shouldBeNil: true},
		// null element is met -> error
		{json: `{"smallints": [44, null]}`, shouldBeNil: true},
		{json: `{"ints": [44, null]}`, shouldBeNil: true},
		{json: `{"longs": [44, null]}`, shouldBeNil: true},
		{json: `{"floats": [44, null]}`, shouldBeNil: true},
		{json: `{"doubles": [44, null]}`, shouldBeNil: true},
		{json: `{"strings": ["str", null]}`, shouldBeNil: true},
		{json: `{"boolTrues": [true, null]}`, shouldBeNil: true},
		{json: `{"intObjs": [{"int":44}, null]}`, shouldBeNil: true},
		// failed to encode nested object (mandatory field is not set) -> error
		{json: `{"intObjs": [{"int":null}]}`, shouldBeNil: true},
	}
	for _, wrong := range wrongs {
		b.Reset(nil)
		bytes, nilled, err := b.ApplyJSONAndToBytes([]byte(wrong.json))
		require.Nil(bytes, wrong)
		require.Error(err, wrong)
		require.Nil(nilled)
		if wrong.shouldBeNil {
			require.True(b.IsNil(), wrong.json)
		} else {
			require.False(b.IsNil(), wrong.json)
		}
	}

	// apply all values
	bytes, nilled, err := b.ApplyJSONAndToBytes([]byte(`{"smallints": [50, 51], "ints": [44, 45], "longs": [42, 43], "floats": [0.124, 0.125],
		"doubles": [0.126, 0.127], "strings": ["str1", "str2"], "boolTrues": [true, true], "boolFalses": [false,false],
		"bytes": "BQY=", "bytesBase64":"BQY=", "intsObj":[{"int":42},{"int":43}]}`))
	require.NoError(err)
	require.Nil(nilled)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{50, 51}, []int32{44, 45}, []int64{42, 43}, []float32{0.124, 0.125}, []float64{0.126, 0.127},
		[]string{"str1", "str2"}, []bool{true, true}, []bool{false, false}, []byte{5, 6}, []byte{5, 6},
		[]interface{}{[]interface{}{int32(42)}, []interface{}{int32(43)}})

	// append arrays
	bytes, nilled, err = b.ApplyJSONAndToBytes([]byte(`{"smallints": [52, 53], "ints": [46, 47], "longs": [48, 49], "floats": [0.128, 0.129],
		"doubles": [0.130, 0.131], "strings": ["str3", "str4"], "boolTrues": [false, false], "boolFalses": [true, true],
		"bytes": "BQY=", "bytesBase64":"BQY=", "intsObj":[{"int":50},{"int":51}]}`))
	require.NoError(err)
	require.Nil(nilled)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{50, 51, 52, 53}, []int32{44, 45, 46, 47}, []int64{42, 43, 48, 49}, []float32{0.124, 0.125, 0.128, 0.129}, []float64{0.126, 0.127, 0.130, 0.131},
		[]string{"str1", "str2", "str3", "str4"}, []bool{true, true, false, false}, []bool{false, false, true, true}, []byte{5, 6, 5, 6}, []byte{5, 6, 5, 6},
		[]interface{}{[]interface{}{int32(42)}, []interface{}{int32(43)}, []interface{}{int32(50)}, []interface{}{int32(51)}})

	// unset all using nulls and empty arrays
	jsons := [][]byte{
		[]byte(`{"smallints": null, "ints": null, "longs": null, "floats": null, "doubles": null, "strings": null, "boolTrues": null, "boolFalses": null,"bytes": null, "bytesBase64":null, "intsObj":null}`),
		[]byte(`{"smallints": [], "ints": [], "longs": [], "floats": [],"doubles": [], "strings": [], "boolTrues": [], "boolFalses": [],"bytes": "", "bytesBase64":"", "intsObj":[]}`),
	}
	for _, json := range jsons {
		// unset all on existing -> nothing to store
		bytes, nilled, err = b.ApplyJSONAndToBytes(json)
		require.NoError(err)
		require.Nil(bytes)
		require.Equal(allFields, nilled)

		// initially not set -> nothing to store
		b1 := NewBuffer(s)
		bytes, nilled, err := b1.ApplyJSONAndToBytes(json)
		require.NoError(err)
		require.Nil(bytes)
		require.Equal(allFields, nilled)
		b1.Release()
	}
	b.Release()

	require.Zero(GetObjectsInUse())
}

func TestApplyJSON(t *testing.T) {
	require := require.New(t)
	schemeRoot, err := YamlToScheme(allTypesYaml)
	require.NoError(err)
	schemeNested := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeRoot.AddNested("nested1", schemeNested, false)
	schemeRoot.AddNested("nested2", schemeNested, false)
	allFields := make([]string, 0, len(schemeRoot.Fields))
	for _, f := range schemeRoot.Fields {
		allFields = append(allFields, f.Name)
	}

	// apply empty
	b := NewBuffer(schemeRoot)
	jsons := map[string][]byte{
		"nil":       nil,
		"empty str": []byte(""),
		"empty obj": []byte("{}"),
		"null json": []byte("null"),
	}
	for desc, js := range jsons {
		bytes, nilled, err := b.ApplyJSONAndToBytes(js)
		require.NoError(err, desc)
		require.Nil(bytes, desc)
		require.Nil(nilled)
	}

	// apply all nulls -> empty, `nilled` contains field names whose values are effectively nil
	bytes, nilled, err := b.ApplyJSONAndToBytes([]byte(`{"smallint": null, "string": null, "long": null, "int": null, "float": null,
	"double": null, "byte": null, "boolTrue": null, "boolFalse": null, "nested1": null, "nested2":{}}`))
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)

	// errors on wrong type or JSON
	wrongs := []struct {
		json        string
		shouldBeNil bool
	}{
		{json: `{"string": 42}`, shouldBeNil: true},
		{json: `{"long": "str"}`},
		{json: `{"smallint": "str"}`},
		{json: `{"int": "str"}`},
		{json: `{"float": "str"}`},
		{json: `{"double": "str"}`},
		{json: `{"byte": "str"}`},
		{json: `{"boolTrue": "str"}`},
		{json: `{"nested1": 42}`},
		{json: `{"nested1": []}`},
		{json: `{"string": wrong}`, shouldBeNil: true},
		{json: `{"long": wrong}`, shouldBeNil: true},
		{json: `{"smallint": wrong}`, shouldBeNil: true},
		{json: `{"int": wrong}`, shouldBeNil: true},
		{json: `{"float": wrong}`, shouldBeNil: true},
		{json: `{"double": wrong}`, shouldBeNil: true},
		{json: `{"byte": wrong}`, shouldBeNil: true},
		{json: `{"boolTrue": wrong}`, shouldBeNil: true},
		{json: `{"nested1": wrong}`, shouldBeNil: true},
		{json: `{"unknown": 42}`, shouldBeNil: true},
		{json: `{wrong}`, shouldBeNil: true},
		{json: `wrong`, shouldBeNil: true},
		// mandatory field in nested object is null -> error
		{json: `{"nested1": {"price": 42}}`},
		{json: `{"nested1": {"quantity": null}}`},
	}
	for _, wrong := range wrongs {
		b.Reset(nil)
		bytes, nilled, err := b.ApplyJSONAndToBytes([]byte(wrong.json))
		require.Nil(bytes, wrong)
		require.Error(err, wrong)
		require.Nil(nilled)
		if wrong.shouldBeNil {
			require.True(b.IsNil(), wrong.json)
		} else {
			require.False(b.IsNil(), wrong.json)
		}
	}

	// apply all values
	bytes, nilled, err = b.ApplyJSONAndToBytes([]byte(`{"smallint": 46, "string": "str", "long": 42, "int": 43, "float": 0.124,
		"double": 0.125, "byte": 6, "boolTrue": true, "boolFalse": false,
		"nested1": {"price": 0.126,"quantity":44}, "nested2": {"price": 0.127,"quantity":45}}`))
	require.NoError(err)
	require.Nil(nilled)
	bytes = copyBytes(bytes)
	b.Release()
	require.Zero(GetObjectsInUse())
	b = ReadBuffer(bytes, schemeRoot)
	testFieldValues(t, b, int16(46), int32(43), int64(42), float32(0.124), float64(0.125), "str", true, false, byte(6),
		[]interface{}{float32(0.126), int32(44)}, []interface{}{float32(0.127), int32(45)})
	b.Release()

	// unset all
	// note: nested2:{} - mandatory field is not set but ok because empty object means no object
	b = ReadBuffer(bytes, schemeRoot)
	bytes, nilled, err = b.ApplyJSONAndToBytes([]byte(`{"smallint": null, "string": null, "long": null, "int": null, "float": null,
		"double": null, "byte": null, "boolTrue": null, "boolFalse": null, "nested1": null, "nested2":{}}`))
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestAllValues(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(allTypesYaml)
	require.NoError(err)
	sNested := NewScheme()
	sNested.AddField("int", FieldTypeInt32, false)
	s.AddNested("nes", sNested, false)
	allFields := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		allFields = append(allFields, f.Name)
	}

	b := NewBuffer(s)
	testEmpty(require, b)

	// no data -> nothing
	builderBytes, nilled, err := b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Nil(nilled)
	require.False(b.IsModified())

	// all is nil -> nothing
	for _, f := range s.Fields {
		b.Set(f.Name, nil)
	}
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	require.True(b.IsModified())

	// empty strings are not stored
	b.Set("string", "")
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	require.True(b.IsModified())
	b.Set("string", []byte{})
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	require.True(b.IsModified())

	// wrong types (except float64 for numeric fields) -> error
	b.Release()
	wrongs := map[string][]interface{}{
		"smallint":  {int64(1), float32(1), "str", false, byte(1)},
		"int":       {int64(1), float32(1), "str", false, byte(1), int16(1)},
		"long":      {int32(1), float32(1), "str", false, byte(1), int16(1)},
		"float":     {int64(1), int32(1), "str", false, byte(1), int16(1)},
		"double":    {int64(1), float32(1), int32(1), "str", false, byte(1), int16(1)},
		"string":    {int64(1), float32(1), float64(1), int32(1), false, byte(1), int16(1)},
		"boolTrue":  {int64(1), float32(1), float64(1), "str", int32(1), byte(1), int16(1)},
		"boolFalse": {int64(1), float32(1), float64(1), "str", int32(1), byte(1), int16(1)},
		"byte":      {int64(1), float32(1), "str", false, int32(1), int16(1)},
		"nes":       {int64(1), float32(1), float64(1), "str", false, byte(1), int32(1), int16(1)},
	}
	for fn, wrongArr := range wrongs {
		for _, wrong := range wrongArr {
			b = NewBuffer(s)
			b.Set(fn, wrong)
			builderBytes, nilled, err = b.ToBytesNilled()
			require.Nil(builderBytes)
			require.Error(err)
			require.Nil(nilled)
			require.True(b.IsModified())
			b.Release()
		}
	}

	// int->int16, -> int32 etc overflow
	b.Release()
	wrongTypes := map[string]int{
		"smallint": math.MaxInt64,
		"int":      math.MaxInt64,
		"byte":     math.MaxInt64,
	}
	for fn, overflowingInt := range wrongTypes {
		b = NewBuffer(s)
		b.Set(fn, overflowingInt)
		builderBytes, nilled, err = b.ToBytesNilled()
		require.Error(err, fn)
		require.Nil(builderBytes)
		require.Nil(nilled)
		require.True(b.IsModified())
		b.Release()
	}

	// set untyped int for numeric fields
	untypedInts := map[string]int{
		"int":      1,
		"long":     2,
		"float":    3,
		"double":   4,
		"byte":     5,
		"smallint": 6,
	}
	for n, untypedInt := range untypedInts {
		b = NewBuffer(s)
		b.Set(n, untypedInt)
		bytes, err := b.ToBytes()
		require.NoError(err)
		bytes = copyBytes(bytes)
		b.Release()
		b = ReadBuffer(bytes, s)
		switch s.FieldsMap[n].Ft {
		case FieldTypeByte:
			require.Equal(byte(untypedInt), b.Get(n).(byte), n)
		case FieldTypeInt16:
			require.Equal(int16(untypedInt), b.Get(n).(int16), n)
		case FieldTypeInt32:
			require.Equal(int32(untypedInt), b.Get(n).(int32), n)
		case FieldTypeInt64:
			require.Equal(int64(untypedInt), b.Get(n).(int64), n)
		case FieldTypeFloat32:
			require.Equal(float32(untypedInt), b.Get(n).(float32), n)
		case FieldTypeFloat64:
			require.Equal(float64(untypedInt), b.Get(n).(float64), n)
		}
		b.Release()
	}

	// fill values
	b = NewBuffer(s)
	b.Set("smallint", int16(5))
	b.Set("int", int32(1))
	b.Set("long", int64(2))
	b.Set("float", float32(0.1))
	b.Set("double", float64(0.2))
	b.Set("string", "str")
	b.Set("boolTrue", true)
	b.Set("boolFalse", false)
	b.Set("byte", byte(3))
	bNested := NewBuffer(sNested)
	bNested.Set("int", 4)
	b.Set("nes", bNested)
	bytesFilled, nilled, err := b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	require.True(b.IsModified())
	bytesFilled = copyBytes(bytesFilled)
	b.Release()
	b = ReadBuffer(bytesFilled, s)
	expectedValues := []interface{}{int16(5), int32(1), int64(2), float32(0.1), float64(0.2), "str", true, false, byte(3), []interface{}{int32(4)}}
	testFieldValues(t, b, expectedValues...)

	// ToBytesWithBuilder on unmodified Buffer -> return underlying byte array
	b.Reset(bytesFilled)
	bl := flatbuffers.NewBuilder(0)
	require.NoError(b.ToBytesWithBuilder(bl))
	builderBytes = copyBytes(bl.FinishedBytes())
	b.Release()
	b = ReadBuffer(builderBytes, s)
	testFieldValues(t, b, expectedValues...)

	// GetBytes will return ToBytes() which will return the underlying byte array here
	b.Reset(b.GetBytes())
	testFieldValues(t, b, expectedValues...)

	// ToBytes() on modified Buffer -> re-encode existing + modifications
	// modify the buffer to force re-encode, otherwise underlying byte array will be returned
	b.Set("int", b.Get("int"))
	bytesFilled, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	bytesFilled = copyBytes(bytesFilled)
	b.Release()
	b = ReadBuffer(bytesFilled, s)
	testFieldValues(t, b, expectedValues...)

	// set nested object to an empty object -> no nested object
	bNested = NewBuffer(sNested)
	b.Set("nes", bNested)
	builderBytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Contains(nilled, "nes")
	builderBytes = copyBytes(builderBytes)
	b.Release()
	b = ReadBuffer(builderBytes, s)
	require.Nil(b.Get("nes"))
	b.Release()

	// unset values by one (check false is returned by typed Get*())
	expectedValuesCopy := make([]interface{}, len(expectedValues))
	copy(expectedValuesCopy, expectedValues)
	for i, f := range s.Fields {
		b = ReadBuffer(bytesFilled, s)
		expectedValuesCopy[i] = nil
		b.Set(f.Name, nil)
		bytes, nilled, err := b.ToBytesNilled()
		require.NoError(err)
		require.Equal([]string{f.Name}, nilled)
		bytes = copyBytes(bytes)
		b.Release()
		b = ReadBuffer(bytes, s)
		testFieldValues(t, b, expectedValuesCopy...)
		expectedValuesCopy[i] = expectedValues[i]
		b.Release()
	}

	// unset values
	b = ReadBuffer(bytesFilled, s)
	for _, f := range s.Fields {
		b.Set(f.Name, nil)
	}
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	b.Release()

	// set existing string to an empty string is equal to unset
	b = NewBuffer(s)
	b.Set("string", "str")
	builderBytes, err = b.ToBytes()
	require.NoError(err)
	builderBytes = copyBytes(builderBytes)
	b.Release()
	b = ReadBuffer(builderBytes, s)
	b.Set("string", "")
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal([]string{"string"}, nilled)
	b.Release()
	b = ReadBuffer(builderBytes, s)
	b.Set("string", []byte{})
	builderBytes, nilled, err = b.ToBytesNilled()
	require.Nil(builderBytes)
	require.NoError(err)
	require.Equal([]string{"string"}, nilled)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func testEmpty(require *require.Assertions, b *Buffer) {
	for _, f := range b.Scheme.Fields {
		require.Nil(b.Get(f.Name), f.Name)
		_, ok := b.GetString(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetBool(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetByte(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetInt32(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetInt64(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetFloat32(f.Name)
		require.False(ok, f.Name)
		_, ok = b.GetFloat64(f.Name)
		require.False(ok, f.Name)
	}
	require.False(b.IsModified())
}

func TestApplyMap(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(allTypesYaml)
	require.NoError(err)
	sNested := NewScheme()
	sNested.AddField("int", FieldTypeInt32, false)
	s.AddNested("nes", sNested, false)
	allFields := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		allFields = append(allFields, f.Name)
	}

	// applied nil -> nothing to store
	b := NewBuffer(s)
	require.NoError(b.ApplyMap(nil))
	bytes, nilled, err := b.ToBytesNilled()
	require.Nil(bytes)
	require.NoError(err)
	require.Nil(nilled)
	require.False(b.IsModified())

	// applied empty -> nothing to store
	require.NoError(b.ApplyMap(map[string]interface{}{}))
	bytes, nilled, err = b.ToBytesNilled()
	require.Nil(bytes)
	require.NoError(err)
	require.Nil(nilled)
	require.False(b.IsModified())

	// applied nil fields -> nothing to store
	require.NoError(b.ApplyMap(map[string]interface{}{
		"smallint":  nil,
		"int":       nil,
		"long":      nil,
		"float":     nil,
		"double":    nil,
		"string":    nil,
		"boolTrue":  nil,
		"boolFalse": nil,
		"byte":      nil,
		"nes":       nil,
	}))
	bytes, nilled, err = b.ToBytesNilled()
	require.Nil(bytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	require.True(b.IsModified())

	// wrong types -> error
	wrongs := []struct {
		m            map[string]interface{}
		errorOnApply bool
	}{
		{m: map[string]interface{}{"smallint": "str"}},
		{m: map[string]interface{}{"int": "str"}},
		{m: map[string]interface{}{"long": "str"}},
		{m: map[string]interface{}{"float": "str"}},
		{m: map[string]interface{}{"double": "str"}},
		{m: map[string]interface{}{"string": 1}},
		{m: map[string]interface{}{"boolTrue": "str"}},
		{m: map[string]interface{}{"byte": "str"}},
		{m: map[string]interface{}{"nes": "str"}, errorOnApply: true},
		{m: map[string]interface{}{"nes": map[string]interface{}{
			"unknownField": 42,
		}}, errorOnApply: true},
		{m: map[string]interface{}{"unknown": 42}, errorOnApply: true},
	}
	b.Release()
	for _, wrong := range wrongs {
		b = NewBuffer(s)
		if wrong.errorOnApply {
			require.Error(b.ApplyMap(wrong.m))
		} else {
			require.NoError(b.ApplyMap(wrong.m))
		}
		bytes, nilled, err = b.ToBytesNilled()
		require.Nil(bytes)
		require.Empty(nilled)
		if wrong.errorOnApply {
			require.NoError(err)
		} else {
			require.Error(err)
		}
		b.Release()
	}

	// apply values
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(map[string]interface{}{
		"smallint":  int16(5),
		"int":       int32(1),
		"long":      int64(2),
		"float":     float32(0.1),
		"double":    float64(0.2),
		"string":    "str",
		"boolTrue":  true,
		"boolFalse": false,
		"byte":      byte(3),
		"nes": map[string]interface{}{
			"int": int32(4),
		},
	}))
	_, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	require.NoError(b.CommitChanges())
	testFieldValues(t, b, int16(5), int32(1), int64(2), float32(0.1), float64(0.2), "str", true, false, byte(3), []interface{}{int32(4)})

	// unset values
	require.NoError(b.ApplyMap(map[string]interface{}{
		"smallint":  nil,
		"int":       nil,
		"long":      nil,
		"float":     nil,
		"double":    nil,
		"string":    nil,
		"boolTrue":  nil,
		"boolFalse": nil,
		"byte":      nil,
		"nes":       nil,
	}))
	bytes, nilled, err = b.ToBytesNilled()
	require.Nil(bytes)
	require.NoError(err)
	require.Equal(allFields, nilled)
	b.Release()

	// apply json map
	b = NewBuffer(s)
	jsonStr := []byte(`{"smallint": 5, "int": 1, "long": 2, "float": 0.1, "double": 0.2, "string": "str", "boolTrue": true, "boolFalse": false, "byte": 3, "nes": {"int": 4}}`)
	m := map[string]interface{}{}
	require.NoError(json.Unmarshal(jsonStr, &m))
	require.NoError(b.ApplyMap(m))
	_, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Empty(nilled)
	require.NoError(b.CommitChanges())
	testFieldValues(t, b, int16(5), int32(1), int64(2), float32(0.1), float64(0.2), "str", true, false, byte(3), []interface{}{int32(4)})

	// unset from json
	jsonStr = []byte(`{"smallint": null, "string": null, "long": null, "int": null, "float": null, "double": null, "byte": null, "boolTrue": null, "boolFalse": null, "nes": null}`)
	m = map[string]interface{}{}
	require.NoError(json.Unmarshal(jsonStr, &m))
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestApplyMapArrays(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(arraysAllTypesYaml)
	require.NoError(err)
	b := NewBuffer(s)
	allFields := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		allFields = append(allFields, f.Name)
	}

	// empty, nothing nilled
	ms := []map[string]interface{}{
		nil,
		{},
	}
	for _, m := range ms {
		require.NoError(b.ApplyMap(m))
		bytes, nilled, err := b.ToBytesNilled()
		require.Nil(bytes)
		require.NoError(err)
		require.Nil(nilled)
	}

	// empty, all nilled
	ms = []map[string]interface{}{
		{
			"smallints":   nil,
			"ints":        nil,
			"longs":       nil,
			"floats":      nil,
			"doubles":     nil,
			"strings":     nil,
			"boolTrues":   nil,
			"boolFalses":  nil,
			"bytes":       nil,
			"bytesBase64": nil,
			"intsObj":     nil,
		},
		{
			"smallints":   []int16{},
			"ints":        []int32{},
			"longs":       []int64{},
			"floats":      []float32{},
			"doubles":     []float64{},
			"strings":     []string{},
			"boolTrues":   []bool{},
			"boolFalses":  []bool{},
			"bytes":       []byte{},
			"bytesBase64": "",
			"intsObj":     []interface{}{},
		},
	}
	for _, m := range ms {
		require.NoError(b.ApplyMap(m))
		bytes, nilled, err := b.ToBytesNilled()
		require.Nil(bytes)
		require.NoError(err)
		require.Equal(allFields, nilled)
	}

	// errors
	wrongs := []struct {
		m            map[string]interface{}
		errorOnApply bool
	}{
		// wrong types -> error: non-array provided
		{m: map[string]interface{}{"smallints": "str"}},
		{m: map[string]interface{}{"longs": "str"}},
		{m: map[string]interface{}{"ints": "str"}},
		{m: map[string]interface{}{"floats": "str"}},
		{m: map[string]interface{}{"doubles": "str"}},
		{m: map[string]interface{}{"bytes": "str"}}, // failed to decode as base64
		{m: map[string]interface{}{"boolTrues": "str"}},
		{m: map[string]interface{}{"intsObj": 42}, errorOnApply: true},
		{m: map[string]interface{}{"unknown": 42}, errorOnApply: true},
		// wrong types -> error: array of wrong type provided
		{m: map[string]interface{}{"smallints": []int64{42}}},
		{m: map[string]interface{}{"strings": []int16{42}}},
		{m: map[string]interface{}{"longs": []int16{42}}},
		{m: map[string]interface{}{"ints": []int16{42}}},
		{m: map[string]interface{}{"floats": []int16{42}}},
		{m: map[string]interface{}{"doubles": []int16{42}}},
		{m: map[string]interface{}{"bytes": []int16{42}}},
		{m: map[string]interface{}{"boolTrues": []int16{42}}},
		{m: map[string]interface{}{"intsObj": []int16{42}}, errorOnApply: true},
		// non-base64 is provided for byte array -> error
		{m: map[string]interface{}{"bytes": "wrong base64"}},
		{m: map[string]interface{}{"bytes": []int32{1}}},
		// failed to decode nested array -> error
		{m: map[string]interface{}{"intsObj": []interface{}{
			map[string]interface{}{"int": "str"},
		}}},
		// nil element is met -> error
		{m: map[string]interface{}{"smallints": []interface{}{44, nil}}},
		{m: map[string]interface{}{"ints": []interface{}{44, nil}}},
		{m: map[string]interface{}{"longs": []interface{}{44, nil}}},
		{m: map[string]interface{}{"floats": []interface{}{44, nil}}},
		{m: map[string]interface{}{"doubles": []interface{}{44, nil}}},
		{m: map[string]interface{}{"strings": []interface{}{44, nil}}},
		{m: map[string]interface{}{"boolTrues": []interface{}{44, nil}}},
		{m: map[string]interface{}{"intsObj": []interface{}{map[string]interface{}{"int": 44}, nil}}, errorOnApply: true},
		// failed to encode an array element (required field notset) -> error
		{m: map[string]interface{}{"intsObj": []interface{}{map[string]interface{}{"int": nil}}}},
		// failed to apply nested array of objects -> error
		{m: map[string]interface{}{"intsObj": []interface{}{map[string]interface{}{"unknownField": 42}}}, errorOnApply: true},
	}
	b.Release()
	b = NewBuffer(s)
	for _, wrong := range wrongs {
		b.Reset(nil)
		if wrong.errorOnApply {
			require.Error(b.ApplyMap(wrong.m), wrong)
		} else {
			require.NoError(b.ApplyMap(wrong.m), wrong)
		}
		bytes, nilled, err := b.ToBytesNilled()
		require.Nil(bytes, wrong)
		require.Nil(nilled)
		if wrong.errorOnApply {
			require.NoError(err, wrong)
		} else {
			require.Error(err, wrong)
		}
	}
	b.Release()

	// set values
	m := map[string]interface{}{
		"smallints":   []int16{9, 10},
		"ints":        []int32{1, 2},
		"longs":       []int64{3, 4},
		"floats":      []float32{0.1, 0.2},
		"doubles":     []float64{0.3, 0.4},
		"strings":     []string{"str1", "str2"},
		"boolTrues":   []bool{true, true},
		"boolFalses":  []bool{false, false},
		"bytes":       []byte{7, 8},
		"bytesBase64": "BQY=",
		"intsObj": []interface{}{
			map[string]interface{}{
				"int": int32(7),
			},
		},
	}
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err := b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(7)}})

	// append with typed arrays. Types of all numerics are matched to the scheme
	m = map[string]interface{}{
		"smallints":   []int16{15, 16},
		"ints":        []int32{9, 10},
		"longs":       []int64{11, 12},
		"floats":      []float32{0.5, 0.6},
		"doubles":     []float64{0.7, 0.8},
		"strings":     []string{"str3", "str4"},
		"boolTrues":   []bool{false, false},
		"boolFalses":  []bool{true, true},
		"bytes":       []byte{13, 14},
		"bytesBase64": "BQY=",
		"intsObj": []interface{}{
			map[string]interface{}{
				"int": int32(8),
			},
		},
	}
	require.NoError(b.ApplyMap(m))
	bytesFilled, nilled, err := b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	bytesFilled = copyBytes(bytesFilled)
	b.Release()
	b = ReadBuffer(bytesFilled, s)
	testFieldValues(t, b, []int16{9, 10, 15, 16}, []int32{1, 2, 9, 10}, []int64{3, 4, 11, 12}, []float32{0.1, 0.2, 0.5, 0.6}, []float64{0.3, 0.4, 0.7, 0.8}, []string{"str1", "str2", "str3", "str4"}, []bool{true, true, false, false},
		[]bool{false, false, true, true}, []byte{7, 8, 13, 14}, []byte{5, 6, 5, 6}, []interface{}{[]interface{}{int32(7)}, []interface{}{int32(8)}})
	b.Release()

	// append with []interfaces. Simulate map is unmarshaled from JSON
	b = ReadBuffer(bytes, s)
	m = map[string]interface{}{
		"smallints":   []interface{}{float64(15), float64(16)},
		"ints":        []interface{}{float64(9), float64(10)},
		"longs":       []interface{}{float64(11), float64(12)},
		"floats":      []interface{}{float64(0.5), float64(0.6)},
		"doubles":     []interface{}{float64(0.7), float64(0.8)},
		"strings":     []interface{}{"str3", "str4"},
		"boolTrues":   []interface{}{false, false},
		"boolFalses":  []interface{}{true, true},
		"bytes":       []byte{13, 14}, // []interface{}{byte(13), byte(14)} is nonsense
		"bytesBase64": "BQY=",
		"intsObj": []interface{}{
			map[string]interface{}{
				"int": int32(8),
			},
		},
	}
	require.NoError(b.ApplyMap(m))
	bytesFilled, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	bytesFilled = copyBytes(bytesFilled)
	b.Release()
	b = ReadBuffer(bytesFilled, s)
	testFieldValues(t, b, []int16{9, 10, 15, 16}, []int32{1, 2, 9, 10}, []int64{3, 4, 11, 12}, []float32{0.1, 0.2, 0.5, 0.6}, []float64{0.3, 0.4, 0.7, 0.8}, []string{"str1", "str2", "str3", "str4"}, []bool{true, true, false, false},
		[]bool{false, false, true, true}, []byte{7, 8, 13, 14}, []byte{5, 6, 5, 6}, []interface{}{[]interface{}{int32(7)}, []interface{}{int32(8)}})
	b.Release()

	// unset all by nils
	m = map[string]interface{}{
		"smallints":   nil,
		"ints":        nil,
		"longs":       nil,
		"floats":      nil,
		"doubles":     nil,
		"strings":     nil,
		"boolTrues":   nil,
		"boolFalses":  nil,
		"bytes":       nil,
		"bytesBase64": nil,
		"intsObj":     nil,
	}
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)
	b.Release()

	// unset all by empty arrays
	b = ReadBuffer(bytesFilled, s)
	m = map[string]interface{}{
		"smallints":   []int16{},
		"ints":        []int32{},
		"longs":       []int64{},
		"floats":      []float32{},
		"doubles":     []float64{},
		"strings":     []string{},
		"boolTrues":   []bool{},
		"boolFalses":  []bool{},
		"bytes":       []byte{},
		"bytesBase64": []byte{},
		"intsObj":     []interface{}{},
	}
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)
	b.Release()

	// unset all by empty arrays from json (check []float64 for numerics)
	// note: `bytes` will be unmarshaled to []interface{}{}. Should be []byte or base64 string
	jsonStr := []byte(`{"smallints": [], "ints":[],"longs":[],"floats":[],"doubles":[],"strings":[],"boolTrues":[],"boolFalses":[],"bytes":null,"bytesBase64": "", "intsObj":[]}`)
	m = map[string]interface{}{}
	require.NoError(json.Unmarshal(jsonStr, &m))
	b = ReadBuffer(bytesFilled, s)
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)
	b.Release()

	// load from json. All numerics are float64. No errors expected despite type are not matched to the scheme
	jsonStr = []byte(`{"smallints":[6, 7], "ints":[1, 2],"longs":[3, 4],"floats":[0.1, 0.2],"doubles":[0.3, 0.4],"strings":["str1", "str2"],"boolTrues":[true, true],"boolFalses":[false, false],
		"bytes":"BQY=","bytesBase64": "BQY=", "intsObj":[{"int": 5}]}`)
	m = map[string]interface{}{}
	require.NoError(json.Unmarshal(jsonStr, &m))
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(nilled)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{6, 7}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{5, 6}, []byte{5, 6}, []interface{}{[]interface{}{int32(5)}})
	b.Release()

	// unset all by nulls from json
	// note: `bytes` will be unmarshaled to []interface{}{}. Should be []byte or base64 string
	jsonStr = []byte(`{"smallints":null,"ints":null,"longs":null,"floats":null,"doubles":null,"strings":null,"boolTrues":null,"boolFalses":null,"bytes":null,"bytesBase64": null, "intsObj":null}`)
	m = map[string]interface{}{}
	require.NoError(json.Unmarshal(jsonStr, &m))
	b = ReadBuffer(bytesFilled, s)
	require.NoError(b.ApplyMap(m))
	bytes, nilled, err = b.ToBytesNilled()
	require.NoError(err)
	require.Nil(bytes)
	require.Equal(allFields, nilled)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestToJSONAndToJSONMap(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(arraysAllTypesYaml)
	s.AddNested("intObj", s.GetNestedScheme("intsObj"), false)
	require.NoError(err)
	b := NewBuffer(s)

	// empty -> empty json and map
	empties := []map[string]interface{}{
		nil,
		{
			"smallints":   []int16{},
			"ints":        []int32{},
			"longs":       []int64{},
			"floats":      []float32{},
			"doubles":     []float64{},
			"strings":     []string{},
			"boolTrues":   []bool{},
			"boolFalses":  []bool{},
			"bytes":       []byte{},
			"bytesBase64": "",
			"intsObj":     []interface{}{},
			"intObj":      map[string]interface{}{},
		},
		{},
		{
			"smallints":   nil,
			"ints":        nil,
			"longs":       nil,
			"floats":      nil,
			"doubles":     nil,
			"strings":     nil,
			"boolTrues":   nil,
			"boolFalses":  nil,
			"bytes":       nil,
			"bytesBase64": nil,
			"intsObj":     nil,
			"intObj":      nil,
		},
	}

	for _, empty := range empties {
		b.ApplyMap(empty)
		require.Equal([]byte("{}"), b.ToJSON())
		require.Empty(b.ToJSONMap())
	}
	b.Release()

	// set values
	m := map[string]interface{}{
		"smallints":   []int16{9, 10},
		"ints":        []int32{1, 2},
		"longs":       []int64{3, 4},
		"floats":      []float32{0.1, 0.2},
		"doubles":     []float64{0.3, 0.4},
		"strings":     []string{"str1", "str2"},
		"boolTrues":   []bool{true, true},
		"boolFalses":  []bool{false, false},
		"bytes":       []byte{7, 8},
		"bytesBase64": []byte{5, 6},
		"intsObj": []interface{}{
			map[string]interface{}{
				"int": int32(7),
			},
		},
		"intObj": map[string]interface{}{
			"int": int32(-7),
		},
	}
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)

	// test ToJSON
	jsonBytes := b.ToJSON()
	b.Release()
	b = NewBuffer(s)
	bytes, _, err = b.ApplyJSONAndToBytes(jsonBytes)
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(7)}}, []interface{}{int32(-7)})

	// case when intsObj is []*Buffer: Set(name, []*Buffer) is called
	intsObjs := make([]*Buffer, 0, 1)
	intsObj := NewBuffer(s.GetNestedScheme("intsObj"))
	intsObj.Set("int", 8)
	intsObjs = append(intsObjs, intsObj)
	b.Set("intsObj", intsObjs)
	jsonBytes = b.ToJSON()
	b.Release()
	b = NewBuffer(s)
	bytes, _, err = b.ApplyJSONAndToBytes(jsonBytes)
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(8)}}, []interface{}{int32(-7)})
	b.Release()

	// case when intsObj is *buffersSlice: ApplyMap() called
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	m = b.ToJSONMap()
	b.Release()
	b = NewBuffer(s)
	b.ApplyMap(m) // here array of objects is *bufferSlice
	b.ToJSON()    // just use case when array of objects is *bufferSlice
	b.Release()
	b = NewBuffer(s)
	bytes, _, err = b.ApplyJSONAndToBytes(jsonBytes)
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(8)}}, []interface{}{int32(-7)})
	b.Release()

	// test ToJSONMap
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	m = b.ToJSONMap()
	b.Release()
	b = NewBuffer(s)
	b.ApplyMap(m)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(7)}}, []interface{}{int32(-7)})

	// case when intsObj is []*Buffer: Set(name, []*Buffer) called
	intsObjs = make([]*Buffer, 0, 1)
	intsObj = NewBuffer(s.GetNestedScheme("intsObj"))
	intsObj.Set("int", 9)
	intsObjs = append(intsObjs, intsObj)
	b.Set("intsObj", intsObjs)
	m = b.ToJSONMap()
	b.Release()
	b = NewBuffer(s)
	b.ApplyMap(m)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(9)}}, []interface{}{int32(-7)})
	b.Release()

	// case when intsObj is *buffersSlice: ApplyMap() called
	b = NewBuffer(s)
	require.NoError(b.ApplyMap(m))
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	m = b.ToJSONMap()
	b.Release()
	b = NewBuffer(s)
	b.ApplyMap(m)     // *bufferSlice is used
	m = b.ToJSONMap() // *bufferSlice is used on map filling
	b.Release()
	b = NewBuffer(s)
	b.ApplyMap(m)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{9, 10}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true},
		[]bool{false, false}, []byte{7, 8}, []byte{5, 6}, []interface{}{[]interface{}{int32(9)}}, []interface{}{int32(-7)})

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestSchemeToFromYAML(t *testing.T) {
	require := require.New(t)
	schemeNested := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeNested.Name = "nes"
	schemeNestedArr := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeNestedArr.Name = "nesarr"
	schemeRoot := NewScheme().
		AddField("name", FieldTypeString, false).
		AddNested("nes", schemeNested, true).
		AddNestedArray("nesarr", schemeNestedArr, true).
		AddField("last", FieldTypeInt32, false)
	bytes, err := yaml.Marshal(schemeRoot)
	require.NoError(err)
	schemeNew := NewScheme()
	require.NoError(yaml.Unmarshal(bytes, &schemeNew))

	require.Equal(schemeRoot.Fields, schemeNew.Fields)
	require.Equal(schemeRoot.FieldsMap, schemeNew.FieldsMap)

	schemeNew = NewScheme()
	err = yaml.Unmarshal([]byte("wrong "), &schemeNew)
	require.Error(err)

	y := "wrong yaml"
	_, err = YamlToScheme(y)
	require.Error(err)
	require.Error(yaml.Unmarshal([]byte(y), &schemeNew))

	y = "name: wrongType"
	_, err = YamlToScheme(y)
	require.Error(err)
	require.Error(yaml.Unmarshal([]byte(y), &schemeNew))

	y = `
nested:
  nestedField: wrongType`
	_, err = YamlToScheme(y)
	require.Error(err)
	require.Error(yaml.Unmarshal([]byte(y), &schemeNew))
	y = `
nested:
  wrong`
	_, err = YamlToScheme(y)
	require.Error(err)
	require.Error(yaml.Unmarshal([]byte(y), &schemeNew))
}

func TestMandatoryFields(t *testing.T) {
	require := require.New(t)
	scheme, err := YamlToScheme(schemeMandatory)
	require.NoError(err)
	b := NewBuffer(scheme)
	bytes, err := b.ToBytes()
	require.Error(err)
	require.Nil(bytes)

	b.Set("name", "str")
	bytes, err = b.ToBytes()
	require.Error(err)
	require.Nil(bytes)

	b.Set("price", 0.123)
	bytes, err = b.ToBytes()
	require.NoError(err)
	require.NotNil(bytes)
	b.Release()

	b = ReadBuffer(bytes, scheme)
	bytes, err = b.ToBytes()
	require.NoError(err)
	require.NotNil(bytes)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestNestedBasic(t *testing.T) {
	require := require.New(t)
	schemeNested := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeRoot := NewScheme().
		AddField("name", FieldTypeString, false).
		AddNested("nes", schemeNested, false).
		AddField("last", FieldTypeInt32, false)

	// initially nil
	b := NewBuffer(schemeRoot)
	bytes, err := b.ToBytes()
	require.NoError(err)
	require.Nil(bytes)
	require.Nil(b.Get("name"))
	require.Nil(b.Get("nes"))
	require.Nil(b.Get("last"))

	// nested still nil after Get() and not modify
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, schemeRoot)
	require.Nil(b.Get("nes"))

	// fill
	bNested := NewBuffer(schemeNested)
	bNested.Set("price", 0.123)
	bNested.Set("quantity", 42)
	b.Set("name", "str")
	b.Set("nes", bNested)
	b.Set("last", 42)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()

	b = ReadBuffer(bytes, schemeRoot)
	require.Equal("str", b.Get("name"))
	require.Equal(int32(42), b.Get("last"))

	bNested = b.Get("nes").(*Buffer)
	require.Equal(int32(42), bNested.Get("quantity"))
	require.Equal(float32(0.123), bNested.Get("price"))

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestNestedAdvanced(t *testing.T) {
	require := require.New(t)

	schemeNested := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeRoot := NewScheme().
		AddField("name", FieldTypeString, false).
		AddNested("nes", schemeNested, true).
		AddField("last", FieldTypeInt32, false)
	b := NewBuffer(schemeRoot)

	// fill
	bNested := NewBuffer(schemeNested)
	bNested.Set("price", 0.123)
	bNested.Set("quantity", 42)
	b.Set("name", "str")
	b.Set("last", 42)

	// error if mandatory object is not set
	bytes, err := b.ToBytes()
	require.Error(err)
	require.Nil(bytes)
	b.Set("nes", nil)
	bytes, err = b.ToBytes()
	require.Error(err)
	require.Nil(bytes)

	// set mandatory object
	b.Set("nes", bNested)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()

	// modify nested
	b = ReadBuffer(bytes, schemeRoot)
	bNested = b.Get("nes").(*Buffer)
	bNested.Set("quantity", 43)
	bNested.Set("price", 0.124)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, schemeRoot)
	require.Equal("str", b.Get("name"))
	require.Equal(int32(42), b.Get("last"))
	bNested = b.Get("nes").(*Buffer)
	require.Equal(int32(43), bNested.Get("quantity"))
	require.Equal(float32(0.124), bNested.Get("price"))

	// non-*Buffer is provided -> error
	b.Set("nes", []int32{0, 1})
	bytes, err = b.ToBytes()
	require.Nil(bytes)
	require.Error(err)
	b.Set("nes", bNested)

	// error if unset mandatory in nested
	bNested.Set("quantity", nil)
	bytes, err = b.ToBytes()
	require.Nil(bytes)
	require.Error(err)

	// error if unset nested
	b.Set("nes", nil)
	bytes, err = b.ToBytes()
	require.Error(err)
	require.Nil(bytes)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestArraysBasic(t *testing.T) {
	require := require.New(t)
	s := NewScheme()
	s.AddArray("longs", FieldTypeInt64, false)

	// initial
	b := NewBuffer(s)
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	require.Nil(b.Get("longs"))

	// set and read
	longs := []int64{5, 6}
	b.Set("longs", longs)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	longsArr := b.GetInt64Array("longs")
	require.Equal(2, longsArr.Len())
	require.Equal(int64(5), longsArr.At(0))
	require.Equal(int64(6), longsArr.At(1))
	require.Panics(func() { longsArr.At(-1) })
	require.Panics(func() { longsArr.At(2) })
	require.Nil(b.GetInt64Array("unexisting"))

	// Non-modified array should be copied on ToBytes()
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	longsArr = b.GetInt64Array("longs")
	require.Equal(2, longsArr.Len())
	require.Equal(int64(5), longsArr.At(0))
	require.Equal(int64(6), longsArr.At(1))

	//test Array struct
	longsActual := b.Get("longs").([]int64)
	require.Equal(longs, longsActual)

	// modify
	longs = []int64{7, 8, 9}
	b.Set("longs", longs)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	longsArr = b.GetInt64Array("longs")
	require.Equal(3, longsArr.Len())
	require.Equal(int64(7), longsArr.At(0))
	require.Equal(int64(8), longsArr.At(1))
	require.Equal(int64(9), longsArr.At(2))

	// unset
	b.Set("longs", nil)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	require.Nil(b.Get("longs"))

	// set to empty -> nil
	longs = []int64{}
	b.Set("longs", longs)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	require.Nil(b.Get("longs"))

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestArrays(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(arraysAllTypesYaml)
	require.NoError(err)
	b := NewBuffer(s)

	// Get*Array on empty -> nil I*Array
	require.Nil(b.GetInt16Array("smallints"))
	require.Nil(b.GetInt32Array("ints"))
	require.Nil(b.GetInt64Array("longs"))
	require.Nil(b.GetFloat32Array("floats"))
	require.Nil(b.GetFloat64Array("doubles"))
	require.Nil(b.GetStringArray("strings"))
	require.Nil(b.GetBoolArray("boolTrues"))
	require.Nil(b.GetByteArray("bytes"))

	// empty and nil arrays -> nothing
	tests := map[string][]interface{}{
		"smallints": {nil, []int16{}},
		"ints":      {nil, []int32{}},
		"longs":     {nil, []int64{}},
		"floats":    {nil, []float32{}},
		"doubles":   {nil, []float64{}},
		"boolTrues": {nil, []bool{}},
		"bytes":     {nil, "", []byte{}},
		"strings":   {nil, []string{}, [][]byte{}},
		"intsObj":   {nil, []*Buffer{}, getBufferSlice(0)},
	}
	b.Release()
	for fn, values := range tests {
		for _, value := range values {
			// set
			b = NewBuffer(s)
			b.Set(fn, value)
			bytes, err := b.ToBytes()
			require.NoError(err, fn, value)
			require.Nil(bytes, fn, value)
			b.Release()
			// append
			b = NewBuffer(s)
			b.Append(fn, value)
			bytes, err = b.ToBytes()
			require.NoError(err, fn, value)
			require.Nil(bytes, fn, value)
			b.Release()
		}
	}

	testsErrors := map[string][]func(b *Buffer){
		"smallints": {
			func(b *Buffer) { b.Set("smallints", 42) },
			func(b *Buffer) { b.Set("smallints", []int64{}) },
		},
		"ints": {
			func(b *Buffer) { b.Set("ints", 42) },
			func(b *Buffer) { b.Set("ints", []int16{}) },
		},
		"longs": {
			func(b *Buffer) { b.Set("longs", 42) },
			func(b *Buffer) { b.Set("longs", []int16{}) },
		},
		"floats": {
			func(b *Buffer) { b.Set("floats", 42) },
			func(b *Buffer) { b.Set("floats", []int16{}) },
		},
		"doubles": {
			func(b *Buffer) { b.Set("doubles", 42) },
			func(b *Buffer) { b.Set("doubles", []int16{}) },
		},
		"boolTrues": {
			func(b *Buffer) { b.Set("boolTrues", 42) },
			func(b *Buffer) { b.Set("boolTrues", []int16{}) },
		},
		"bytes": {
			func(b *Buffer) { b.Set("bytes", 42) },
			func(b *Buffer) { b.Set("bytes", []int16{}) },
			func(b *Buffer) { b.Set("bytes", "wrong base64") },
		},
		"strings": {
			func(b *Buffer) { b.Set("strings", 42) },
			func(b *Buffer) { b.Set("strings", []int16{}) },
		},
		"intsObj": {
			func(b *Buffer) { b.Set("intsObj", 42) },
			func(b *Buffer) { b.Set("intsObj", []int16{}) },
			func(b *Buffer) {
				// nil element is met in []*Buffer -> error
				nested := NewBuffer(s.GetNestedScheme("intsObj"))
				nested.Set("int", 42)
				b.Set("intsObj", []*Buffer{nested, nil})
			},

			func(b *Buffer) {
				// nil element is met in *bufferSlice -> error. Impossible to test this on ToBytes() after ApplyMap()
				// because ApplyMap() itselffails if nil is met
				nested := NewBuffer(s.GetNestedScheme("intsObj"))
				nested.Set("int", 42)
				bs := getBufferSlice(0)
				bs.Scheme = nested.Scheme
				bs.Owner = b
				bs.Slice = append(bs.Slice, nested)
				bs.Slice = append(bs.Slice, nil)
				b.Set("intsObj", bs)
			},
			func(b *Buffer) {
				// failed to encode an element (required field is not set) -> error
				nested := NewBuffer(s.GetNestedScheme("intsObj"))
				b.Set("intsObj", []*Buffer{nested, nil})
			},
		},
	}

	for fn, tests := range testsErrors {
		for _, test := range tests {
			b = NewBuffer(s)
			test(b)
			bytes, err := b.ToBytes()
			require.Error(err, fn)
			require.Nil(bytes, fn)
			b.Release()
		}
	}

	// append to nothing is equal to Set()
	b = NewBuffer(s)
	b.Append("unknown", 42) // nothing happens, no error
	b.Append("smallints", []int16{7, 8})
	b.Append("ints", []int32{1, 2})
	b.Append("longs", []int64{3, 4})
	b.Append("floats", []float32{0.1, 0.2})
	b.Append("doubles", []float64{0.3, 0.4})
	b.Append("strings", []string{"str1", "str2"})
	b.Append("boolTrues", []bool{true, true})
	b.Append("boolFalses", []bool{false, false})
	b.Append("bytes", []byte{1, 2})
	b.Append("bytesBase64", "BQY=")
	bNestedArr := make([]*Buffer, 0, 2)
	bNested := NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 5)
	bNestedArr = append(bNestedArr, bNested)
	bNested = NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 6)
	bNestedArr = append(bNestedArr, bNested)
	b.Append("intsObj", bNestedArr)
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{7, 8}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true}, []bool{false, false},
		[]byte{1, 2}, []byte{5, 6}, []interface{}{[]interface{}{int32(5)}, []interface{}{int32(6)}})
	b.Release()

	// set values
	b = NewBuffer(s)
	b.Set("smallints", []int16{7, 8})
	b.Set("ints", []int32{1, 2})
	b.Set("longs", []int64{3, 4})
	b.Set("floats", []float32{0.1, 0.2})
	b.Set("doubles", []float64{0.3, 0.4})
	b.Set("strings", []string{"str1", "str2"})
	b.Set("boolTrues", []bool{true, true})
	b.Set("boolFalses", []bool{false, false})
	b.Set("bytes", []byte{1, 2})
	b.Set("bytesBase64", "BQY=")
	bNestedArr = make([]*Buffer, 0, 2)
	bNested = NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 5)
	bNestedBytes, err := bNested.ToBytes()
	require.NoError(err)
	bNestedBytes = copyBytes(bNestedBytes)
	bNestedArr = append(bNestedArr, bNested)
	bNested = NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 6)
	bNestedArr = append(bNestedArr, bNested)
	b.Set("intsObj", bNestedArr)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{7, 8}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true}, []bool{false, false},
		[]byte{1, 2}, []byte{5, 6}, []interface{}{[]interface{}{int32(5)}, []interface{}{int32(6)}})

	// non-modified arrays should be copied
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{7, 8}, []int32{1, 2}, []int64{3, 4}, []float32{0.1, 0.2}, []float64{0.3, 0.4}, []string{"str1", "str2"}, []bool{true, true}, []bool{false, false},
		[]byte{1, 2}, []byte{5, 6}, []interface{}{[]interface{}{int32(5)}, []interface{}{int32(6)}})

	// check the correct bytes are returned on (array element).GetBytes(). Was: the entire `bytes` returned
	oa := b.Get("intsObj").(*ObjectArray)
	require.True(oa.Next())
	bb := oa.Buffer.GetBytes()
	require.Equal(bNestedBytes, bb)

	// append existing
	b.Append("smallints", []int16{13, 14})
	b.Append("ints", []int32{7, 8})
	b.Append("longs", []int64{9, 10})
	b.Append("floats", []float32{0.5, 0.6})
	b.Append("doubles", []float64{0.7, 0.8})
	b.Append("strings", []string{"str3", "str4"})
	b.Append("boolTrues", []bool{false, false})
	b.Append("boolFalses", []bool{true, true})
	b.Append("bytes", []byte{11, 12})
	b.Append("bytesBase64", "BQY=")
	bNestedArr = make([]*Buffer, 0, 2)
	bNested = NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 11)
	bNestedArr = append(bNestedArr, bNested)
	bNested = NewBuffer(s.GetNestedScheme("intsObj"))
	bNested.Set("int", 12)
	bNestedArr = append(bNestedArr, bNested)
	b.Append("intsObj", bNestedArr)
	bytes, err = b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, s)
	testFieldValues(t, b, []int16{7, 8, 13, 14}, []int32{1, 2, 7, 8}, []int64{3, 4, 9, 10}, []float32{0.1, 0.2, 0.5, 0.6}, []float64{0.3, 0.4, .7, 0.8}, []string{"str1", "str2", "str3", "str4"},
		[]bool{true, true, false, false}, []bool{false, false, true, true}, []byte{1, 2, 11, 12}, []byte{5, 6, 5, 6},
		[]interface{}{[]interface{}{int32(5)}, []interface{}{int32(6)}, []interface{}{int32(11)}, []interface{}{int32(12)}})

	b.Release()
	require.Zero(GetObjectsInUse())

}

func TestCopyBytes(t *testing.T) {
	require := require.New(t)
	s := NewScheme().
		AddField("name", FieldTypeString, false).
		AddField("id", FieldTypeInt32, false).
		AddArray("longs", FieldTypeInt64, false).
		AddField("float", FieldTypeFloat32, false)

	// initial
	b := NewBuffer(s)
	b.Set("name", "str")
	b.Set("id", 42)
	b.Set("longs", []int64{45, 46})
	b.Set("float", 0.123)

	// make buffer unmodified
	require.NoError(b.CommitChanges())

	// CommitChanges() on an unmodified buffer -> nothing happens, no error
	require.NoError(b.CommitChanges())

	require.Equal("str", b.Get("name"))
	require.Equal(int32(42), b.Get("id"))
	arr := b.Get("longs").([]int64)
	require.Equal(int64(45), arr[0])
	require.Equal(int64(46), arr[1])
	require.Equal(float32(0.123), b.Get("float"))

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestCorrectBytesFromNested(t *testing.T) {
	require := require.New(t)
	/*
		nes:
		  fld: int32
		ReadBuffer(Get("nes").GetBytes()).Get("fld") should work properly
		was: root bytes returned, there is no fld
	*/
	sNested := NewScheme()
	sNested.AddField("fld", FieldTypeInt32, false)
	sRoot := NewScheme()
	sRoot.AddNested("nes", sNested, false)

	bNested := NewBuffer(sNested)
	bRoot := NewBuffer(sRoot)
	bNested.Set("fld", 42)
	bRoot.Set("nes", bNested)

	bytes, err := bRoot.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	bRoot.Release()

	bRoot = ReadBuffer(bytes, sRoot)
	bNested = bRoot.Get("nes").(*Buffer)

	bytes = bNested.GetBytes()
	bytes = copyBytes(bytes)
	bRoot.Release()

	bNested = ReadBuffer(bytes, sNested)
	require.Equal(int32(42), bNested.Get("fld"))

	bNested.Release()
	require.Zero(GetObjectsInUse())
}

func TestObjectAsBytesInv(t *testing.T) {
	require := require.New(t)
	bl := flatbuffers.NewBuilder(0)
	strOffset := bl.CreateString("nes1")
	bl.StartObject(2)
	bl.PrependUOffsetTSlot(0, strOffset, 0)
	bl.PrependInt32(42)
	no := bl.EndObject()
	// bl.PrependInt32(int32(len(bl.Bytes)))
	bl.Finish(no)
	bytesNested := bl.FinishedBytes()

	bl = flatbuffers.NewBuilder(0)
	strOffsetOut := bl.CreateString("out")
	strOffsetOut2 := bl.CreateString("out2")
	nestedObj := bl.CreateByteVector(bytesNested) // bytesNested will be corrupted here if bl.Reset() is used instead of bl = flatbuffers.NewBuilder(0)
	bl.StartObject(5)
	bl.PrependInt32(43)
	bl.PrependUOffsetTSlot(1, strOffsetOut, 0)
	bl.PrependUOffsetTSlot(2, nestedObj, 0)
	bl.PrependInt32(44)
	bl.PrependUOffsetTSlot(4, strOffsetOut2, 0)
	bl.Finish(bl.EndObject())

	bytesOut := bl.FinishedBytes()

	outTab := &flatbuffers.Table{}
	outTab.Bytes = bytesOut
	outTab.Pos = flatbuffers.GetUOffsetT(bytesOut)

	nestedOffset := flatbuffers.UOffsetT(outTab.Offset(flatbuffers.VOffsetT((2+2)*2))) + outTab.Pos
	nestedTab := &flatbuffers.Table{}
	nestedTab.Bytes = outTab.ByteVector(nestedOffset)
	require.True(reflect.DeepEqual(bytesNested, nestedTab.Bytes))
	nestedTab.Pos = flatbuffers.GetUOffsetT(nestedTab.Bytes)

	nestedStrOffset := flatbuffers.UOffsetT(nestedTab.Offset(flatbuffers.VOffsetT((0+2)*2))) + nestedTab.Pos

	require.Equal("nes1", byteSliceToString(nestedTab.ByteVector(nestedStrOffset)))

	require.Zero(GetObjectsInUse())
}

func TestIterateFields(t *testing.T) {
	require := require.New(t)
	schemeRoot, err := YamlToScheme(allTypesYaml)
	require.NoError(err)
	schemeNested := NewScheme().
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, true)
	schemeRoot.AddNested("nested1", schemeNested, false).
		AddNested("nested2", schemeNested, false).
		AddField("nil", FieldTypeInt32, false)

	// iterate on empty does nothing
	b := NewBuffer(schemeRoot)
	b.IterateFields(nil, func(name string, value interface{}) bool {
		t.Fatal()
		return true
	})

	// only valuable fields are iterated
	b.Set("double", 0.125)
	b.Set("string", "str")
	bNested := NewBuffer(schemeNested)
	bNested.Set("quantity", 42)
	b.Set("nested1", bNested)
	bytes, err := b.ToBytes()
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	b = ReadBuffer(bytes, schemeRoot)
	fieldsMap := mapFromArray([]string{"double", "string", "nested1"})
	b.IterateFields(nil, func(name string, value interface{}) bool {
		switch name {
		case "double":
			require.Equal(float64(0.125), value)
		case "string":
			require.Equal("str", value)
		case "nested1":
			bNested := value.(*Buffer)
			require.Nil(bNested.Get("price"))
			require.Equal(int32(42), bNested.Get("quantity"))
		default:
			t.Fatal(name)
		}
		delete(fieldsMap, name)
		return true
	})
	require.Empty(fieldsMap)

	// test filled
	bytes, nilled, err := b.ApplyJSONAndToBytes([]byte(`{"smallint": 46, "string": "str", "long": 42, "int": 43, "float": 0.124,
		"double": 0.125, "byte": 6, "boolTrue": true, "boolFalse": false,
		"nested1": {"price": 0.126,"quantity":44}, "nested2": {"price": 0.127,"quantity":45}, "nil": null}`))
	require.NoError(err)
	bytes = copyBytes(bytes)
	b.Release()
	require.Equal([]string{"nil"}, nilled)
	b = ReadBuffer(bytes, schemeRoot)
	fields := make([]string, 0, len(schemeRoot.Fields))
	for _, f := range schemeRoot.Fields {
		fields = append(fields, f.Name)
	}
	fieldsMap = mapFromArray(fields)
	delete(fieldsMap, "nil")
	b.IterateFields(nil, func(name string, value interface{}) bool {
		switch name {
		case "smallint":
			require.Equal(int16(46), value)
		case "string":
			require.Equal("str", value)
		case "long":
			require.Equal(int64(42), value)
		case "int":
			require.Equal(int32(43), value)
		case "float":
			require.Equal(float32(0.124), value)
		case "double":
			require.Equal(float64(0.125), value)
		case "byte":
			require.Equal(byte(6), value)
		case "boolTrue":
			require.Equal(true, value)
		case "boolFalse":
			require.Equal(false, value)
		case "nested1":
			bNested := value.(*Buffer)
			require.Equal(float32(0.126), bNested.Get("price"))
			require.Equal(int32(44), bNested.Get("quantity"))
		case "nested2":
			bNested := value.(*Buffer)
			require.Equal(float32(0.127), bNested.Get("price"))
			require.Equal(int32(45), bNested.Get("quantity"))
		default:
			t.Fatal(name)
		}
		delete(fieldsMap, name)
		return true
	})
	require.Empty(fieldsMap)

	// test iteration stop
	fieldsMap = mapFromArray([]string{"int", "long", "float"})
	b.IterateFields(nil, func(name string, value interface{}) bool {
		delete(fieldsMap, name)
		return name != "float"
	})
	require.Empty(fieldsMap) // `float` is 3rd according to scheme

	// test iterate over specified fields only which has a value (skip nil)
	fields = []string{"double", "string", "nested1", "nil"}
	fieldsMap = mapFromArray(fields)
	b.IterateFields(fields, func(name string, value interface{}) bool {
		switch name {
		case "string":
			require.Equal("str", value)
		case "double":
			require.Equal(float64(0.125), value)
		case "nested1":
			bNested := value.(*Buffer)
			require.Equal(float32(0.126), bNested.Get("price"))
			require.Equal(int32(44), bNested.Get("quantity"))
		default:
			t.Fatal(name)
		}
		delete(fieldsMap, name)
		return true
	})
	require.Len(fieldsMap, 1)
	require.NotNil(fieldsMap["nil"])

	// test iteration stop on iterate over specified fields
	fields = []string{"string", "double", "nested1"}
	fieldsMap = mapFromArray(fields)
	b.IterateFields(fields, func(name string, value interface{}) bool {
		delete(fieldsMap, name)
		switch name {
		case "string":
			require.Equal("str", value)
		case "double":
			return false
		default:
			t.Fatal(name)
		}
		return true
	})
	require.Len(fieldsMap, 1)
	require.NotNil(fieldsMap["nested1"])

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestGetNestedScheme(t *testing.T) {
	require := require.New(t)
	bNested := NewScheme()
	bRoot := NewScheme()
	bRoot.AddNested("nes", bNested, false)

	require.Equal(bNested, bRoot.GetNestedScheme("nes"))
	require.Nil(bRoot.GetNestedScheme("unknown"))
}

func TestPreviousResultDamageOnReuse(t *testing.T) {
	require := require.New(t) //nolint SA4006 bug??
	t.Skip("unstable. Use as an example only")
	s, err := YamlToScheme(schemeStr)
	require.NoError(err)
	b := NewBuffer(s)
	b.Set("name", "str")
	b.Set("quantity", 42)
	bytes1, err := b.ToBytes()
	require.NoError(err)
	bytes1Copy := copyBytes(bytes1) // create ethalon copy of bytes1

	b.Release()
	// neither `b` nor `bytes1` must not be used from now on

	b = NewBuffer(s)
	// now b is valid, bytes1 - is not

	b.Set("name", "str")
	b.Set("quantity", 43)
	_, err = b.ToBytes() // bytes1 damaged here
	require.NoError(err)
	require.NotEqual(bytes1, bytes1Copy)

	b.Release()
	require.Zero(GetObjectsInUse())
}

func TestRelease(t *testing.T) {
	require := require.New(t)
	s, err := YamlToScheme(allTypesYaml)
	require.NoError(err)
	b := NewBuffer(s)

	// was a bug: release twice -> put to buffer pool twice the same object.
	// result is that consecutive NewBuffer(); NewBuffer() calls returns the same buffer! (because it was put to the pool twice)
	b.Release()
	b.Release()

	b1 := NewBuffer(s)
	b2 := NewBuffer(s)
	require.NotSame(b1, b2)

	b1.Release()
	b2.Release()
	require.Zero(GetObjectsInUse())
}

func Benchmark_ArrayOfObjectsSet_Dyno(b *testing.B) {
	s := NewScheme()
	sNested := NewScheme()
	sNested.AddField("int", FieldTypeInt32, false)
	s.AddNestedArray("ints", sNested, false)

	b.ResetTimer()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			bfNested := NewBuffer(sNested)
			bfNested.Set("int", 42)
			bufs := []*Buffer{bfNested}
			bf := NewBuffer(s)
			bf.Set("ints", bufs)
			if _, err := bf.ToBytes(); err != nil {
				b.Fatal(err)
			}
			bf.Release()
		}
	})
	require.Zero(b, GetObjectsInUse())
}

func BenchmarkS_ArrayOfObjectsAppend_ToBytes_Dyno(b *testing.B) {
	s := NewScheme()
	sNested := NewScheme()
	sNested.AddField("int", FieldTypeInt32, false)
	s.AddNestedArray("ints", sNested, false)

	bfNested := NewBuffer(sNested)
	bfNested.Set("int", 42)
	bf := NewBuffer(s)
	bufs := []*Buffer{bfNested}

	bf.Set("ints", bufs)
	bytes, err := bf.ToBytes()
	if err != nil {
		b.Fatal(err)
	}
	bytes = copyBytes(bytes)
	bf.Release()

	b.ResetTimer()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			bfNested := NewBuffer(sNested)
			bfNested.Set("int", 42)
			bufs := []*Buffer{bfNested}
			bf := ReadBuffer(bytes, s)
			bf.Append("ints", bufs)
			if _, err := bf.ToBytes(); err != nil {
				b.Fatal(err)
			}
			bf.Release()
		}
	})
	require.Zero(b, GetObjectsInUse())
}

func Benchmark_ArrayOfObjectsAppend_ToBytes_Flat(b *testing.B) {
	bf := flatbuffers.NewBuilder(0)
	bf.StartObject(1)
	bf.PrependInt32(42)
	nestedOffset := bf.EndObject()
	bf.Finish(nestedOffset)

	bf.StartVector(4, 1, 4)
	bf.PrependUOffsetT(nestedOffset)
	vectorOffset := bf.EndVector(1)

	bf.StartObject(1)
	bf.PrependUOffsetTSlot(0, vectorOffset, 0)

	bf.Finish(bf.EndObject())
	bytes := bf.FinishedBytes()

	tab := &flatbuffers.Table{}
	tab.Bytes = bytes
	tab.Pos = flatbuffers.GetUOffsetT(bytes)

	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			bf := flatbuffers.NewBuilder(0)

			// read existing
			existingArrayOffset := flatbuffers.UOffsetT(tab.Offset(flatbuffers.VOffsetT((0+2)*2))) + tab.Pos
			existingArrayVectorOffset := tab.Vector(existingArrayOffset - tab.Pos)

			// read previous
			elemOffset := existingArrayVectorOffset + flatbuffers.UOffsetT(0)
			elem := &flatbuffers.Table{}
			elem.Bytes = bytes
			elem.Pos = tab.Indirect(elemOffset)
			elemNestedValueOffset := flatbuffers.UOffsetT(elem.Offset(flatbuffers.VOffsetT((0+2)*2))) + elem.Pos

			// encodeArray
			// write previous
			bf.StartObject(1)
			bf.PrependInt32(elem.GetInt32(elemNestedValueOffset))
			bf.Slot(0)
			arrayElemObjectPrev := bf.EndObject()
			bf.Finish(arrayElemObjectPrev)

			// write new
			bf.StartObject(1)
			bf.PrependInt32(43)
			bf.Slot(0)
			arrayElemObjectNew := bf.EndObject()
			bf.Finish(arrayElemObjectNew)

			// write array
			bf.StartVector(4, 2, 4)
			bf.PrependUOffsetT(arrayElemObjectPrev)
			bf.PrependUOffsetT(arrayElemObjectNew)
			arrayOffset := bf.EndVector(2)

			// write object with array
			bf.StartObject(1)
			bf.PrependUOffsetTSlot(0, arrayOffset, 0)
			bf.Finish(bf.EndObject())
			_ = bf.FinishedBytes()
		}
	})
}

func Benchmark_Fill_ToBytes_NestedArray_Flat(b *testing.B) {
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			bf := flatbuffers.NewBuilder(0)
			bf.StartObject(1)
			bf.PrependInt32(42)
			nestedOffset := bf.EndObject()
			bf.Finish(nestedOffset)

			bf.StartVector(4, 1, 4)
			bf.PrependUOffsetT(nestedOffset)
			vectorOffset := bf.EndVector(1)

			bf.StartObject(1)
			bf.PrependUOffsetTSlot(0, vectorOffset, 0)

			bf.Finish(bf.EndObject())
			_ = bf.FinishedBytes()
		}
	})
}

func TestReset(t *testing.T) {
	require := require.New(t)
	s := NewScheme().
		AddField("name", FieldTypeString, false).
		AddField("price", FieldTypeFloat32, false).
		AddField("quantity", FieldTypeInt32, false)

	// create new empty, fill and to bytes1
	b := NewBuffer(s)
	b.Set("price", float32(0.123))
	b.Set("quantity", 1)
	bytes1, err := b.ToBytes()
	require.NoError(err)
	bytes1 = copyBytes(bytes1)
	b.Release()

	// create new from bytes1, modify and to bytes2
	b = ReadBuffer(bytes1, s)
	b.Set("price", float32(0.124))
	b.Set("quantity", 2)
	bytes2, err := b.ToBytes()
	require.NoError(err)
	bytes2 = copyBytes(bytes2)
	b.Release()

	// create new from bytes2
	b = ReadBuffer(bytes2, s)
	require.Equal(int32(2), b.Get("quantity"))
	require.Equal(float32(0.124), b.Get("price"))
	b.Set("quantity", 3) // to check modified fields clear later

	// reset to empty
	b.Reset(nil)
	bytes, err := b.ToBytes()
	require.NoError(err)
	// empty object -> nothing to store
	require.Nil(bytes)

	// reset to bytes1
	b.Reset(bytes1)
	require.Equal(int32(1), b.Get("quantity"))
	require.Equal(float32(0.123), b.Get("price"))

	//check modified fields are cleared
	bytes1, err = b.ToBytes()
	require.NoError(err)
	bytes1 = copyBytes(bytes1)
	b.Release()
	b = ReadBuffer(bytes1, s)
	require.Equal(int32(1), b.Get("quantity"))

	// check modifiedFields is not broken
	b.Set("quantity", 5)
	bytes1, err = b.ToBytes()
	require.NoError(err)
	bytes1 = copyBytes(bytes1)
	b.Release()
	b = ReadBuffer(bytes1, s)
	require.Equal(int32(5), b.Get("quantity"))

	b.Release()
	require.Zero(GetObjectsInUse())
}

func mapFromArray(strs []string) map[string]struct{} {
	res := map[string]struct{}{}
	for _, str := range strs {
		res[str] = struct{}{}
	}
	return res
}

func Benchmark_RW_Nested(b *testing.B) {
	sNested := NewScheme()
	sNested.AddField("int", FieldTypeInt32, false)
	sNested.AddField("str", FieldTypeString, false)
	s := NewScheme()
	s.AddNested("nes", sNested, false)
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			buf := NewBuffer(s)
			bufNes := NewBuffer(sNested)
			bufNes.Set("int", 42)
			bufNes.Set("str", "str")
			buf.Set("nes", bufNes)
			if _, err := buf.ToBytes(); err != nil {
				b.Fatal(err)
			}
			buf.Release()
		}
	})
	require.Zero(b, GetObjectsInUse())
}
