// Copyright the Hyperledger Fabric contributors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package metadata

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ================================
// Helpers
// ================================

type stubOS struct {
	ErrGetwd          error
	ReadFileCallCount int
	MetadataDir       string
	ErrReadFile       error
}

func (o *stubOS) Getwd() (string, error) {
	return "", o.ErrGetwd
}

func (o *stubOS) ReadFile(name string) ([]byte, error) {
	o.ReadFileCallCount++

	if o.ErrReadFile != nil {
		return nil, &os.PathError{
			Path: name,
			Err:  o.ErrReadFile,
		}
	}

	if strings.HasSuffix(name, "schema.json") {
		return os.ReadFile(name)
	}

	metadataPath := filepath.Join(o.MetadataDir, MetadataFile)
	if strings.HasSuffix(name, metadataPath) {
		return []byte("{\"info\":{\"title\":\"my contract\",\"version\":\"0.0.1\"},\"contracts\":{},\"components\":{}}"), nil
	}

	return nil, &os.PathError{
		Path: name,
		Err:  fs.ErrNotExist,
	}
}

func (o *stubOS) IsNotExist(err error) bool {
	return os.IsNotExist(err)
}

// ================================
// Tests
// ================================

func TestGetJSONSchema(t *testing.T) {
	expectedSchema, err := readLocalFile("schema/schema.json")
	require.NoError(t, err, "read schema file")

	schema := GetJSONSchema()

	assert.Equal(t, expectedSchema, schema, "should return same schema as in file")
}

func TestGetCompiledSchema(t *testing.T) {
	s1, err := getCompiledSchema()
	require.NoError(t, err)
	require.NotNil(t, s1)

	s2, err := getCompiledSchema()
	require.NoError(t, err)
	assert.Same(t, s1, s2, "should return the same cached compiled schema instance")
}

func TestUnmarshalJSON(t *testing.T) {
	ttm := new(TransactionMetadata)

	err := json.Unmarshal([]byte("{\"name\": 1}"), ttm)
	require.Error(t, err, "should error on bad JSON")
	assert.Regexpf(t, "json: cannot unmarshal number into Go struct field .*\\.name of type string", err.Error(), "should error on bad JSON")

	err = json.Unmarshal([]byte("{\"name\":\"Transaction1\",\"returns\":{\"type\":\"string\"}}"), ttm)
	require.NoError(t, err, "should not error on valid json")
	assert.Equal(t, &TransactionMetadata{Name: "Transaction1", Returns: ReturnMetadata{Schema: spec.StringProperty()}}, ttm, "should setup TransactionMetadata from json bytes")

}

func TestMarshalJSON(t *testing.T) {
	ttm := TransactionMetadata{Name: "Transaction1", Returns: ReturnMetadata{Schema: spec.StringProperty()}}
	bytes, err := json.Marshal(&ttm)

	require.NoError(t, err, "should not error on marshall")
	assert.JSONEqf(t, "{\"name\":\"Transaction1\",\"returns\":{\"type\":\"string\"}}", string(bytes), "should return JSON with returns as schema not object")
}

func TestAppend(t *testing.T) {
	var ccm ContractChaincodeMetadata

	source := ContractChaincodeMetadata{}
	source.Info = new(InfoMetadata)
	source.Info.Title = "A title"
	source.Info.Version = "Some version"

	someContract := ContractMetadata{}
	someContract.Name = "some contract"

	source.Contracts = make(map[string]ContractMetadata)
	source.Contracts["some contract"] = someContract

	someComponent := ObjectMetadata{}

	source.Components = ComponentMetadata{}
	source.Components.Schemas = make(map[string]ObjectMetadata)
	source.Components.Schemas["some component"] = someComponent

	// should use the source info when info is blank
	ccm = ContractChaincodeMetadata{}
	ccm.Append(source)

	assert.Equal(t, source.Info, ccm.Info, "should have used source info when info blank")

	// should use own info when info set
	ccm = ContractChaincodeMetadata{}
	ccm.Info = new(InfoMetadata)
	ccm.Info.Title = "An existing title"
	ccm.Info.Version = "Some existing version"

	someInfo := ccm.Info

	ccm.Append(source)

	assert.Equal(t, someInfo, ccm.Info, "should have used own info when info existing")
	assert.NotEqual(t, source.Info, ccm.Info, "should not use source info when info exists")

	// should use the source contract when contract is 0 length and nil
	ccm = ContractChaincodeMetadata{}
	ccm.Append(source)

	assert.Equal(t, source.Contracts, ccm.Contracts, "should have used source info when contract 0 length map")

	// should use the source contract when contract is 0 length and not nil
	ccm = ContractChaincodeMetadata{}
	ccm.Contracts = make(map[string]ContractMetadata)
	ccm.Append(source)

	assert.Equal(t, source.Contracts, ccm.Contracts, "should have used source info when contract 0 length map")

	// should use own contract when contract greater than 1
	anotherContract := ContractMetadata{}
	anotherContract.Name = "some contract"

	ccm = ContractChaincodeMetadata{}
	ccm.Contracts = make(map[string]ContractMetadata)
	ccm.Contracts["another contract"] = anotherContract

	contractMap := ccm.Contracts

	assert.Equal(t, contractMap, ccm.Contracts, "should have used own contracts when contracts existing")
	assert.NotEqual(t, source.Contracts, ccm.Contracts, "should not have used source contracts when existing contracts")

	// should use source components when components is empty
	ccm = ContractChaincodeMetadata{}
	ccm.Append(source)

	assert.Equal(t, ccm.Components, source.Components, "should use sources components")

	// should use own components when components is empty
	anotherComponent := ObjectMetadata{}

	ccm = ContractChaincodeMetadata{}
	ccm.Components = ComponentMetadata{}
	ccm.Components.Schemas = make(map[string]ObjectMetadata)
	ccm.Components.Schemas["another component"] = anotherComponent

	ccmComponent := ccm.Components

	ccm.Append(source)

	assert.Equal(t, ccmComponent, ccm.Components, "should have used own components")
	assert.NotEqual(t, source.Components, ccm.Components, "should not be same as source components")
}

func TestCompileSchemas(t *testing.T) {
	var err error

	badReturn := ReturnMetadata{
		Schema: spec.RefProperty("non-existent"),
	}

	badParameter := ParameterMetadata{
		Name:   "badParam",
		Schema: spec.RefProperty("non-existent"),
	}

	goodReturn := ReturnMetadata{
		Schema: spec.Int64Property(),
	}

	nilReturn := ReturnMetadata{
		Schema: nil,
	}

	goodParameter1 := ParameterMetadata{
		Name:   "goodParam1",
		Schema: spec.RefProperty("#/components/schemas/someComponent"),
	}

	goodParameter2 := ParameterMetadata{
		Name:   "goodParam2",
		Schema: spec.StringProperty(),
	}

	someComponent := ObjectMetadata{
		Properties: make(map[string]spec.Schema),
		Required:   []string{},
	}
	someTransaction := TransactionMetadata{
		Name: "someTransaction",
	}
	someContract := ContractMetadata{
		Transactions: []TransactionMetadata{someTransaction},
	}

	ccm := ContractChaincodeMetadata{}
	ccm.Components = ComponentMetadata{}
	ccm.Components.Schemas = make(map[string]ObjectMetadata)
	ccm.Components.Schemas["someComponent"] = someComponent
	ccm.Contracts = make(map[string]ContractMetadata)
	ccm.Contracts["someContract"] = someContract

	someTransaction.Returns = badReturn
	someContract.Transactions[0] = someTransaction
	ccm.Contracts["someContract"] = someContract
	err = ccm.CompileSchemas()
	assert.Contains(t, err.Error(), "error compiling schema for someContract [someTransaction]. Return schema invalid.", "should error on bad schema for return value")

	someTransaction.Parameters = []ParameterMetadata{badParameter}
	someContract.Transactions[0] = someTransaction
	ccm.Contracts["someContract"] = someContract
	err = ccm.CompileSchemas()
	assert.Contains(t, err.Error(), "error compiling schema for someContract [someTransaction]. badParam schema invalid.", "should error on bad schema for param value")

	someTransaction.Returns = goodReturn
	someTransaction.Parameters = []ParameterMetadata{goodParameter1, goodParameter2}
	someContract.Transactions[0] = someTransaction
	ccm.Contracts["someContract"] = someContract
	err = ccm.CompileSchemas()
	require.NoError(t, err, "should not error on good metadata")
	validateWithSchemaValidator(t, "goodParam1", make(map[string]any), &ccm.Contracts["someContract"].Transactions[0].Parameters[0])
	validateWithSchemaValidator(t, "goodParam2", "abc", &ccm.Contracts["someContract"].Transactions[0].Parameters[1])
	validateWithSchemaValidator(t, "return", 1, &ccm.Contracts["someContract"].Transactions[0].Returns)
	assert.NotNil(t, ccm.Contracts["someContract"].Transactions[0].Parameters[0].validator, "should set parameter validator")
	assert.NotNil(t, ccm.Contracts["someContract"].Transactions[0].Parameters[1].validator, "should set parameter validator")
	assert.NotNil(t, ccm.Contracts["someContract"].Transactions[0].Returns.validator, "should set return validator")
	require.Error(t, ccm.Contracts["someContract"].Transactions[0].Parameters[1].Validate(reflect.TypeOf(1), "1", 1), "should reject value not matching parameter schema")

	someTransaction.Returns = nilReturn
	someTransaction.Parameters = []ParameterMetadata{goodParameter1, goodParameter2}
	someContract.Transactions[0] = someTransaction
	ccm.Contracts["someContract"] = someContract
	err = ccm.CompileSchemas()
	require.NoError(t, err, "should not error on good metadata when return is nil")
	validateWithSchemaValidator(t, "goodParam1", make(map[string]any), &ccm.Contracts["someContract"].Transactions[0].Parameters[0])
	validateWithSchemaValidator(t, "goodParam2", "abc", &ccm.Contracts["someContract"].Transactions[0].Parameters[1])
	assert.Nil(t, ccm.Contracts["someContract"].Transactions[0].Returns.validator, "should set validator nil on no return")

	nilParameter := ParameterMetadata{
		Name:   "nilParam",
		Schema: nil,
	}
	someTransaction.Returns = goodReturn
	someTransaction.Parameters = []ParameterMetadata{nilParameter, goodParameter2}
	someContract.Transactions[0] = someTransaction
	ccm.Contracts["someContract"] = someContract
	err = ccm.CompileSchemas()
	require.NoError(t, err, "should not error on good metadata when parameter schema is nil")
	assert.Nil(t, ccm.Contracts["someContract"].Transactions[0].Parameters[0].validator, "should set validator nil on parameter with no schema")
	require.NoError(t, ccm.Contracts["someContract"].Transactions[0].Parameters[0].Validate(reflect.TypeOf(1), "1", 1), "should not validate parameter with no schema")
	validateWithSchemaValidator(t, "goodParam2", "abc", &ccm.Contracts["someContract"].Transactions[0].Parameters[1])
}

func TestValidateUncompiled(t *testing.T) {
	param := ParameterMetadata{Name: "param", Schema: spec.StringProperty()}
	require.EqualError(t, param.Validate(reflect.TypeOf("a"), "a", "a"), "cannot validate parameter param. Schema has not been compiled", "should error validating parameter when schema not compiled")

	returns := ReturnMetadata{Schema: spec.StringProperty()}
	require.EqualError(t, returns.Validate(reflect.TypeOf("a"), "a", "a"), "cannot validate return value. Schema has not been compiled", "should error validating return when schema not compiled")

	noSchemaParam := ParameterMetadata{Name: "param"}
	require.NoError(t, noSchemaParam.Validate(reflect.TypeOf(1), "1", 1), "should not validate parameter without schema")

	noSchemaReturn := ReturnMetadata{}
	require.NoError(t, noSchemaReturn.Validate(reflect.TypeOf(1), "1", 1), "should not validate return without schema")
}

type validatable interface {
	Validate(typ reflect.Type, stringValue string, value any) error
}

func validateWithSchemaValidator(t *testing.T, propName string, propValue any, metadata validatable) {
	t.Helper()
	err := metadata.Validate(reflect.TypeOf(propValue), fmt.Sprint(propValue), propValue)
	require.NoError(t, err, "should validate for %s compiled schema", propName)
}

func TestReadMetadataFile(t *testing.T) {
	expectedContractChaincodeMetadata := ContractChaincodeMetadata{}
	metadataBytes := []byte("{\"info\":{\"title\":\"my contract\",\"version\":\"0.0.1\"},\"contracts\":{},\"components\":{}}")
	require.NoError(t, json.Unmarshal(metadataBytes, &expectedContractChaincodeMetadata))

	t.Run("Getwd error reading metadata file", func(t *testing.T) {
		expected := errors.New("some error")
		fakeOS(t, &stubOS{
			ErrGetwd: expected,
		})

		metadata, err := ReadMetadataFile()
		require.ErrorIsf(t, err, expected, "should error when cannot read file due to exec error")
		assert.Equal(t, ContractChaincodeMetadata{}, metadata, "should return blank metadata when cannot read file due to exec error")
	})

	t.Run("Error reading metadata file from contract-metadata directory", func(t *testing.T) {
		stub := &stubOS{
			ErrReadFile: os.ErrNotExist,
		}
		fakeOS(t, stub)

		metadata, err := ReadMetadataFile()
		assert.Equal(t, 2, stub.ReadFileCallCount, "Should check contract-metadata directory if META-INF doesn't contain metadata.json file")
		require.ErrorContainsf(t, err, "failed to read metadata from file", "should error when cannot read file due to read error")
		assert.Equal(t, ContractChaincodeMetadata{}, metadata, "should return blank metadata when cannot read file due to read error")
	})

	t.Run("Returns contract metadata from primary metadata folder", func(t *testing.T) {
		stub := &stubOS{
			MetadataDir: MetadataFolder,
		}
		fakeOS(t, stub)

		metadata, err := ReadMetadataFile()
		require.NoError(t, err, "should not return error when can read file")
		assert.Equal(t, 1, stub.ReadFileCallCount, "should find metadata in META-INF")
		assert.Equal(t, expectedContractChaincodeMetadata, metadata, "should return contract metadata that was in the file")
	})

	t.Run("Returns contract metadata from secondary metadata folder", func(t *testing.T) {
		stub := &stubOS{
			MetadataDir: MetadataFolderSecondary,
		}
		fakeOS(t, stub)

		metadata, err := ReadMetadataFile()
		assert.Equal(t, 2, stub.ReadFileCallCount, "Should check contract-metadata directory if META-INF doesn't contain metadata.json file")
		require.NoError(t, err, "should not return error when can read file")
		assert.Equal(t, expectedContractChaincodeMetadata, metadata, "should return contract metadata that was in the file")
	})
}

func TestValidateAgainstSchema(t *testing.T) {
	fakeOS(t, &stubOS{})

	t.Run("Error on empty metadata", func(t *testing.T) {
		err := ValidateAgainstSchema(ContractChaincodeMetadata{})
		require.EqualError(t, err, "cannot use metadata. Metadata did not match schema:\n1. (root): missing property 'info'\n2. contracts: got null, want object", "should error when metadata given does not match schema")
	})

	t.Run("Valid metadata", func(t *testing.T) {
		metadata, err := ReadMetadataFile()
		require.NoError(t, err)

		err = ValidateAgainstSchema(metadata)
		require.NoError(t, err, "should not error for valid metadata")
	})

	t.Run("Valid component property schema", func(t *testing.T) {
		metadata, err := ReadMetadataFile()
		require.NoError(t, err)

		metadata.Components.Schemas = map[string]ObjectMetadata{
			"Asset": {
				ID: "Asset",
				Properties: map[string]spec.Schema{
					"name":  *spec.StringProperty(),
					"owner": *spec.RefSchema("Owner"),
				},
			},
		}

		err = ValidateAgainstSchema(metadata)
		require.NoError(t, err, "should not error for valid component property schema")
	})

	t.Run("Error on invalid component property schema", func(t *testing.T) {
		metadata, err := ReadMetadataFile()
		require.NoError(t, err)

		invalidLength := int64(-1)
		metadata.Components.Schemas = map[string]ObjectMetadata{
			"Asset": {
				ID: "Asset",
				Properties: map[string]spec.Schema{
					"name": {SchemaProps: spec.SchemaProps{MinLength: &invalidLength}},
				},
			},
		}

		err = ValidateAgainstSchema(metadata)
		require.ErrorContains(t, err, "cannot use metadata. Metadata did not match schema:", "should error for invalid component property schema")
		require.ErrorContains(t, err, "components/schemas/Asset/properties/name/minLength", "should report location of invalid component property schema")
	})
}

func fakeOS(t *testing.T, fake osInterface) {
	previous := osAbs
	t.Cleanup(func() {
		osAbs = previous
	})
	osAbs = fake
}

func readLocalFile(localPath string) ([]byte, error) {
	_, filename, _, _ := runtime.Caller(1)

	schemaPath := path.Join(path.Dir(filename), localPath)

	file, err := os.ReadFile(schemaPath)

	return file, err
}
