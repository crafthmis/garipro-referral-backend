package db

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// pkcs7Pad adds PKCS#7 padding to a byte slice
func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - (len(data) % blockSize)
	padText := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(data, padText...)
}

// pkcs7Unpad removes PKCS#7 padding from a byte slice
func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, errors.New("empty data")
	}

	padding := int(data[length-1])
	if padding > blockSize || padding == 0 {
		return nil, errors.New("invalid padding")
	}

	// Check that all padding bytes have the correct value
	for i := length - padding; i < length; i++ {
		if data[i] != byte(padding) {
			return nil, errors.New("invalid padding")
		}
	}

	return data[:length-padding], nil
}

// EncryptString encrypts a string value
func EncryptString(data string) (string, error) {
	if EncryptionConfig.SecretKey == "" || EncryptionConfig.SecretIV == "" {
		InitializeEncryption()
	}
	if data == "" {
		return data, nil // Nothing to encrypt
	}
	if len(EncryptionConfig.Key) == 0 || len(EncryptionConfig.IV) == 0 {
		// Fail closed: never hand back the plain text as if it were stored encrypted.
		return "", ErrEncryptionInactive
	}

	// Create cipher block
	block, err := aes.NewCipher(EncryptionConfig.Key)
	if err != nil {
		return "", err
	}

	// Create encrypter
	mode := cipher.NewCBCEncrypter(block, EncryptionConfig.IV)

	// Pad data to block size
	paddedData := pkcs7Pad([]byte(data), aes.BlockSize)

	// Encrypt data
	ciphertext := make([]byte, len(paddedData))
	mode.CryptBlocks(ciphertext, paddedData)

	// Return base64 encoded result
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptString decrypts an encrypted string value
func DecryptString(encryptedData string) (string, error) {
	if EncryptionConfig.SecretKey == "" || EncryptionConfig.SecretIV == "" {
		InitializeEncryption()
	}
	if encryptedData == "" || len(EncryptionConfig.Key) == 0 || len(EncryptionConfig.IV) == 0 {
		return encryptedData, nil // No decryption possible
	}

	// Decode base64
	ciphertext, err := base64.StdEncoding.DecodeString(encryptedData)
	if err != nil {
		return encryptedData, err
	}

	// Create cipher block
	block, err := aes.NewCipher(EncryptionConfig.Key)
	if err != nil {
		return encryptedData, err
	}

	// Create decrypter
	mode := cipher.NewCBCDecrypter(block, EncryptionConfig.IV)

	// Decrypt data
	plaintext := make([]byte, len(ciphertext))
	mode.CryptBlocks(plaintext, ciphertext)

	// Unpad data
	unpaddedData, err := pkcs7Unpad(plaintext, aes.BlockSize)
	if err != nil {
		return encryptedData, err
	}

	return string(unpaddedData), nil
}

// GetNormalizedFieldName removes the "encrypted_" prefix if present
func GetNormalizedFieldName(fieldName string) string {
	if len(fieldName) > 10 && strings.HasPrefix(fieldName, "encrypted_") {
		// Return the field name without the "encrypted_" prefix
		return fieldName[10:]
	}
	return fieldName
}

// shouldEncrypt determines if a field should be encrypted
func shouldEncrypt(fieldName, functionName string, options ResponseOption) bool {
	normalizedName := GetNormalizedFieldName(fieldName)

	// Check specific options for this call
	if options.AdditionalEncryptedFields != nil && options.AdditionalEncryptedFields[normalizedName] {
		return true
	}

	// Check prefix - always enabled
	if strings.HasPrefix(fieldName, "encrypted_") {
		return true
	}

	// Check global encrypted fields
	if EncryptionConfig.GlobalEncryptedFields[normalizedName] {
		return true
	}

	// Check function-specific encrypted fields
	if functionFields, exists := EncryptionConfig.FunctionEncryptedFields[functionName]; exists {
		if functionFields[normalizedName] {
			return true
		}
	}

	return false
}

// ParamsToMap converts ordered params to a map for logging
func ParamsToMap(params []OrderedParam) map[string]interface{} {
	result := make(map[string]interface{})
	for _, p := range params {
		result[p.Name] = p.Value
	}
	return result
}

// EncryptOrderedParams encrypts values in OrderedParam array
func EncryptOrderedParams(params []OrderedParam, functionName string, options ResponseOption) ([]OrderedParam, error) {
	if params == nil {
		return []OrderedParam{}, nil
	}

	result := make([]OrderedParam, len(params))
	for i, p := range params {
		normalizedName := GetNormalizedFieldName(p.Name)
		paramName := p.Name
		value := p.Value

		// Check if this value should be encrypted
		if strVal, ok := value.(string); ok && shouldEncrypt(p.Name, functionName, options) {
			// Encrypt the string value
			encryptedVal, err := EncryptString(strVal)
			if err != nil {
				return nil, fmt.Errorf("encrypt parameter %s: %w", p.Name, err)
			}
			value = encryptedVal
		}

		// Use normalized name if name starts with "encrypted_"
		if normalizedName != p.Name {
			paramName = normalizedName
		}

		result[i] = OrderedParam{Name: paramName, Value: value}
	}

	return result, nil
}

// MapToOrderedParams converts a map to ordered parameters with encryption
func MapToOrderedParams(params map[string]interface{}, functionName string, options ResponseOption) ([]OrderedParam, error) {
	if params == nil {
		return []OrderedParam{}, nil
	}

	result := make([]OrderedParam, 0, len(params))

	for k, v := range params {
		normalizedKey := GetNormalizedFieldName(k)
		value := v

		// Check if this is a string that needs encryption
		if strVal, ok := v.(string); ok && shouldEncrypt(k, functionName, options) {
			// Encrypt the string value
			encryptedVal, err := EncryptString(strVal)
			if err != nil {
				return nil, fmt.Errorf("encrypt parameter %s: %w", k, err)
			}
			value = encryptedVal
		}

		// Use normalized key if key starts with "encrypted_"
		paramName := k
		if normalizedKey != k {
			paramName = normalizedKey
		}

		result = append(result, OrderedParam{Name: paramName, Value: value})
	}

	return result, nil
}

// processJSONString processes a JSON string for decryption
func processJSONString(jsonStr string, functionName string, options ResponseOption) (string, error) {
	// If empty or not JSON, return as is
	if jsonStr == "" || (jsonStr[0] != '{' && jsonStr[0] != '[') {
		return jsonStr, nil
	}

	var data interface{}
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		return jsonStr, err
	}

	// Process the data recursively
	processJSONValue(data, "", functionName, options)

	// Re-marshal the processed data
	processed, err := json.Marshal(data)
	if err != nil {
		return jsonStr, err
	}

	return string(processed), nil
}

// processJSONValue recursively processes JSON values for decryption
func processJSONValue(data interface{}, path string, functionName string, options ResponseOption) {
	if data == nil {
		return
	}

	switch v := data.(type) {
	case map[string]interface{}:
		for key, value := range v {
			fieldPath := key
			if path != "" {
				fieldPath = path + "." + key
			}

			// Check if this is a string that needs decryption
			if strVal, ok := value.(string); ok && strVal != "" {
				normalizedKey := GetNormalizedFieldName(key)

				// Check if field should be decrypted
				if shouldEncrypt(key, functionName, options) {
					decryptedVal, err := DecryptString(strVal)
					if err == nil {
						// Update the value with decrypted version
						v[key] = decryptedVal

						// Normalize key if needed
						if normalizedKey != key {
							v[normalizedKey] = decryptedVal
							delete(v, key)
							key = normalizedKey
						}
					}
				}
			}

			// Process nested values
			processJSONValue(value, fieldPath, functionName, options)
		}
	case []interface{}:
		for _, item := range v {
			processJSONValue(item, path, functionName, options)
		}
	}
}

// decryptStructFields decrypts fields in a struct based on configuration
func decryptStructFields(result interface{}, functionName string, options ResponseOption) error {
	if result == nil {
		return nil
	}

	return processValue(reflect.ValueOf(result), "", functionName, options)
}

// processValue handles decryption for different value types
func processValue(val reflect.Value, path string, functionName string, options ResponseOption) error {
	// Handle pointers
	if val.Kind() == reflect.Ptr {
		if val.IsNil() {
			return nil
		}
		return processValue(val.Elem(), path, functionName, options)
	}

	switch val.Kind() {
	case reflect.Struct:
		return processStruct(val, path, functionName, options)
	case reflect.Slice, reflect.Array:
		return processSlice(val, path, functionName, options)
	case reflect.Map:
		return processMap(val, path, functionName, options)
	default:
		return nil // Other types don't need processing
	}
}

// processStruct handles struct field decryption
func processStruct(val reflect.Value, path string, functionName string, options ResponseOption) error {
	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		if !field.CanSet() {
			continue // Skip unexported fields
		}

		fieldType := typ.Field(i)
		fieldName := fieldType.Name
		fieldPath := fieldName
		if path != "" {
			fieldPath = path + "." + fieldName
		}

		// Check if this field should be decrypted
		shouldDecrypt := false

		// Check struct tag
		tag := fieldType.Tag.Get("encrypt")
		if tag == "true" {
			shouldDecrypt = true
		}

		// Check other criteria if not already marked for decryption
		if !shouldDecrypt {
			shouldDecrypt = shouldEncrypt(fieldName, functionName, options)
		}

		// Decrypt string field if needed
		if shouldDecrypt && field.Kind() == reflect.String {
			strVal := field.String()
			if strVal != "" {
				decryptedVal, err := DecryptString(strVal)
				if err == nil {
					field.SetString(decryptedVal)
				}
			}
		}

		// Process nested fields recursively
		if err := processValue(field, fieldPath, functionName, options); err != nil {
			return err
		}
	}

	return nil
}

// processSlice handles slice/array decryption
func processSlice(val reflect.Value, path string, functionName string, options ResponseOption) error {
	for i := 0; i < val.Len(); i++ {
		if err := processValue(val.Index(i), path, functionName, options); err != nil {
			return err
		}
	}
	return nil
}

// processMap handles map decryption
func processMap(val reflect.Value, path string, functionName string, options ResponseOption) error {
	for _, key := range val.MapKeys() {
		fieldName := fmt.Sprintf("%v", key.Interface())
		fieldPath := fieldName
		if path != "" {
			fieldPath = path + "." + fieldName
		}

		mapValue := val.MapIndex(key)

		// Create a new value we can modify
		if mapValue.Kind() == reflect.String {
			strVal := mapValue.String()
			if strVal != "" && shouldEncrypt(fieldName, functionName, options) {
				decryptedVal, err := DecryptString(strVal)
				if err == nil {
					// Need to create a new value to set in map
					newVal := reflect.New(mapValue.Type()).Elem()
					newVal.SetString(decryptedVal)
					val.SetMapIndex(key, newVal)
				}
			}
		} else {
			// For non-string values, we need to create a temporary value we can modify
			if mapValue.Kind() == reflect.Interface {
				mapValue = mapValue.Elem()
			}

			// Only recurse if we have a struct, slice, or map
			if mapValue.Kind() == reflect.Struct ||
				mapValue.Kind() == reflect.Slice ||
				mapValue.Kind() == reflect.Array ||
				mapValue.Kind() == reflect.Map {
				// Create a new copy we can modify
				newVal := reflect.New(mapValue.Type()).Elem()
				newVal.Set(mapValue)

				if err := processValue(newVal, fieldPath, functionName, options); err != nil {
					return err
				}

				// Set the modified value back in the map
				val.SetMapIndex(key, newVal)
			}
		}
	}
	return nil
}
