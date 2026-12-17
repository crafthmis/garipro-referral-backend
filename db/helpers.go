package db

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	// "referral.garipro.com/services" // Removed to fix import cycle
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// TypedParam represents a parameter with an explicit type
type TypedParam struct {
	Value interface{}
	Type  string
}

// JSON parameter type constant
const JSONParamType = "json"

// OrderedParam represents a parameter with a name and value to ensure correct parameter order
type OrderedParam struct {
	Name  string
	Value interface{}
}

// SchemaVersion represents a record of an executed database script
type SchemaVersion struct {
	ScriptName string    `gorm:"column:scriptname"`
	ScriptHash string    `gorm:"column:scripthash"`
	Applied    time.Time `gorm:"column:applied"`
}

// GetSchemaFromContext extracts the tenant schema from the context
func GetSchemaFromContext(ctx context.Context) (string, error) {
	ginCtx, ok := ctx.(*gin.Context)
	if !ok {
		return "", fmt.Errorf("invalid context type")
	}

	tenantSchema, exists := ginCtx.Get("tenant_schema")
	if !exists {
		return "", fmt.Errorf("tenant schema not found in context")
	}

	schemaName, ok := tenantSchema.(string)
	if !ok {
		return "", fmt.Errorf("invalid tenant schema type")
	}

	return schemaName, nil
}

// buildPlaceholders creates SQL parameter placeholders and values from a map
func buildPlaceholders(params map[string]interface{}) (string, []interface{}) {
	if len(params) == 0 {
		return "", []interface{}{}
	}

	// Sort keys for consistent parameter order
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	placeholders := make([]string, 0, len(params))
	values := make([]interface{}, 0, len(params))
	i := 1

	for _, key := range keys {
		param := params[key]

		// Check if this is a TypedParam that needs special handling
		if typedParam, ok := param.(TypedParam); ok {
			if typedParam.Type == JSONParamType {
				// Convert to JSON
				jsonData, err := json.Marshal(typedParam.Value)
				if err != nil {
					jsonData = []byte("{}")
				}
				placeholders = append(placeholders, fmt.Sprintf("$%d::jsonb", i))
				values = append(values, string(jsonData))
			} else {
				// Regular parameter
				placeholders = append(placeholders, fmt.Sprintf("$%d", i))
				values = append(values, typedParam.Value)
			}
		} else {
			// Regular parameter
			placeholders = append(placeholders, fmt.Sprintf("$%d", i))
			values = append(values, param)
		}

		i++
	}

	return strings.Join(placeholders, ", "), values
}

// buildOrderedPlaceholders creates SQL parameter placeholders and values from ordered parameters
func buildOrderedPlaceholders(params []OrderedParam) (string, []interface{}) {
	if len(params) == 0 {
		return "", []interface{}{}
	}

	placeholders := make([]string, 0, len(params))
	values := make([]interface{}, 0, len(params))

	for i, param := range params {
		// Check if this is a TypedParam that needs special handling
		if typedParam, ok := param.Value.(TypedParam); ok {
			if typedParam.Type == JSONParamType {
				// Convert to JSON
				jsonData, err := json.Marshal(typedParam.Value)
				if err != nil {
					jsonData = []byte("{}")
				}
				placeholders = append(placeholders, fmt.Sprintf("$%d::jsonb", i+1))
				values = append(values, string(jsonData))
			} else {
				// Regular parameter
				placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
				values = append(values, typedParam.Value)
			}
		} else {
			// Regular parameter
			placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
			values = append(values, param.Value)
		}
	}

	return strings.Join(placeholders, ", "), values
}

// MapToOrderedParamsBasic converts a map to an array of OrderedParam
func MapToOrderedParamsBasic(params map[string]interface{}) []OrderedParam {
	if params == nil {
		return []OrderedParam{}
	}

	result := make([]OrderedParam, 0, len(params))
	for k, v := range params {
		result = append(result, OrderedParam{Name: k, Value: v})
	}

	return result
}

// executeDBQuery executes a database query with error logging
func executeDBQuery(ctx context.Context, functionName, query string, values []interface{}, result interface{}, params []OrderedParam) error {
	return ExecuteWithErrorLogging(ctx, functionName, func() error {
		return GetDB().WithContext(ctx).Raw(query, values...).Scan(result).Error
	}, ParamsToMap(params))
}

// CallFunctionWithOptions executes a database function with options for response handling
func CallFunctionWithOptions(ctx context.Context, functionName string, params interface{}, result interface{}, options ResponseOption) error {
	var orderedParams []OrderedParam

	// Convert and encrypt parameters
	switch p := params.(type) {
	case nil:
		orderedParams = []OrderedParam{}
	case []OrderedParam:
		var encErr error
		if orderedParams, encErr = EncryptOrderedParams(p, functionName, options); encErr != nil {
			return encErr
		}
	case map[string]interface{}:
		var encErr error
		if orderedParams, encErr = MapToOrderedParams(p, functionName, options); encErr != nil {
			return encErr
		}
	default:
		return fmt.Errorf("unsupported params type: %T", params)
	}

	// Build query placeholders
	placeholders, values := buildOrderedPlaceholders(orderedParams)

	// Handle based on return type
	switch options.ReturnType {
	case ReturnTypeJSON:
		// Function returns JSON
		query := fmt.Sprintf("SELECT %s(%s)", functionName, placeholders)

		var jsonResult string
		if err := executeDBQuery(ctx, functionName, query, values, &jsonResult, orderedParams); err != nil {
			return err
		}

		// Process JSON for decryption
		processedJSON, err := processJSONString(jsonResult, functionName, options)
		if err != nil {
			return err
		}

		// Unmarshal to the target
		return json.Unmarshal([]byte(processedJSON), result)

	case ReturnTypeStruct:
		// Function returns rows that map to struct fields
		query := fmt.Sprintf("SELECT * FROM %s(%s)", functionName, placeholders)

		if err := executeDBQuery(ctx, functionName, query, values, result, orderedParams); err != nil {
			return err
		}

		// Apply decryption
		return decryptStructFields(result, functionName, options)

	case ReturnTypeScalar:
		// Function returns a single value
		query := fmt.Sprintf("SELECT %s(%s)", functionName, placeholders)

		return executeDBQuery(ctx, functionName, query, values, result, orderedParams)

	default:
		return fmt.Errorf("unsupported return type: %s", options.ReturnType)
	}
}

// Update the existing CallFunction to use the new implementation
func CallFunction(ctx context.Context, functionName string, params interface{}, result interface{}) error {
	return CallFunctionWithOptions(ctx, functionName, params, result, DefaultResponseOption())
}

// Update CallProcedure to support encryption/decryption
func CallProcedure(ctx context.Context, procedureName string, params interface{}) error {
	var orderedParams []OrderedParam
	options := DefaultResponseOption()

	// Handle different parameter types with encryption
	switch p := params.(type) {
	case nil:
		orderedParams = []OrderedParam{}
	case []OrderedParam:
		var encErr error
		if orderedParams, encErr = EncryptOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	case map[string]interface{}:
		var encErr error
		if orderedParams, encErr = MapToOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	default:
		return fmt.Errorf("unsupported params type: %T", params)
	}

	// Build query with placeholders
	placeholders, values := buildOrderedPlaceholders(orderedParams)
	query := fmt.Sprintf("CALL %s(%s)", procedureName, placeholders)

	// Execute query
	return ExecuteWithErrorLogging(ctx, procedureName, func() error {
		return GetDB().WithContext(ctx).Exec(query, values...).Error
	}, ParamsToMap(orderedParams))
}

// Update CallTenantFunction to use the new implementation
func CallTenantFunction(ctx context.Context, functionName string, params interface{}, result interface{}) error {
	schema, err := GetSchemaFromContext(ctx)
	if err != nil {
		return err
	}

	// Qualify the function name with schema
	qualifiedName := schema + "." + functionName

	// Use the standard function call with the qualified name
	return CallFunction(ctx, qualifiedName, params, result)
}

// CallTenantFunctionWithOptions executes a tenant-specific database function with options for response handling
func CallTenantFunctionWithOptions(ctx context.Context, functionName string, params interface{}, result interface{}, options ResponseOption) error {
	// Set default return type to JSON if not specified
	if options.ReturnType == "" {
		options.ReturnType = ReturnTypeJSON
	}

	schema, err := GetSchemaFromContext(ctx)
	if err != nil {
		return err
	}

	// Qualify the function name with schema
	qualifiedName := schema + "." + functionName

	// Use the function call with options using the qualified name
	return CallFunctionWithOptions(ctx, qualifiedName, params, result, options)
}

// Update CallTenantProcedure to use the new implementation
func CallTenantProcedure(ctx context.Context, procedureName string, params interface{}) error {
	schema, err := GetSchemaFromContext(ctx)
	if err != nil {
		return err
	}

	// Qualify the procedure name with schema
	qualifiedName := schema + "." + procedureName

	// Use the standard procedure call with the qualified name
	return CallProcedure(ctx, qualifiedName, params)
}

// CallProcedureWithResult executes a stored procedure with OUT parameters and returns the result.
// PostgreSQL returns OUT parameters as columns when called via Raw().Scan().
func CallProcedureWithResult(ctx context.Context, procedureName string, params interface{}, result interface{}) error {
	var orderedParams []OrderedParam
	options := DefaultResponseOption()

	switch p := params.(type) {
	case nil:
		orderedParams = []OrderedParam{}
	case []OrderedParam:
		var encErr error
		if orderedParams, encErr = EncryptOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	case map[string]interface{}:
		var encErr error
		if orderedParams, encErr = MapToOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	default:
		return fmt.Errorf("unsupported params type: %T", params)
	}

	placeholders, values := buildOrderedPlaceholders(orderedParams)
	query := fmt.Sprintf("CALL %s(%s)", procedureName, placeholders)

	return ExecuteWithErrorLogging(ctx, procedureName, func() error {
		return GetDB().WithContext(ctx).Raw(query, values...).Scan(result).Error
	}, ParamsToMap(orderedParams))
}

// CallTenantProcedureWithResult is the tenant-scoped variant of CallProcedureWithResult.
func CallTenantProcedureWithResult(ctx context.Context, procedureName string, params interface{}, result interface{}) error {
	schema, err := GetSchemaFromContext(ctx)
	if err != nil {
		return err
	}
	return CallProcedureWithResult(ctx, schema+"."+procedureName, params, result)
}

// CallProcedureWithMultipleResults executes a stored procedure with multiple OUT parameters.
// outParams maps each OUT column name (as returned by the DB) to a pointer for scanning.
// Example: map[string]interface{}{"out_user_id": &userID, "out_is_new": &isNew}
func CallProcedureWithMultipleResults(ctx context.Context, procedureName string, params interface{}, outParams map[string]interface{}) error {
	var orderedParams []OrderedParam
	options := DefaultResponseOption()

	switch p := params.(type) {
	case nil:
		orderedParams = []OrderedParam{}
	case []OrderedParam:
		var encErr error
		if orderedParams, encErr = EncryptOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	case map[string]interface{}:
		var encErr error
		if orderedParams, encErr = MapToOrderedParams(p, procedureName, options); encErr != nil {
			return encErr
		}
	default:
		return fmt.Errorf("unsupported params type: %T", params)
	}

	placeholders, values := buildOrderedPlaceholders(orderedParams)

	// Append NULL placeholders for each OUT parameter so PostgreSQL can bind them
	for i := 0; i < len(outParams); i++ {
		if placeholders != "" {
			placeholders += ", NULL"
		} else {
			placeholders = "NULL"
		}
	}

	query := fmt.Sprintf("CALL %s(%s)", procedureName, placeholders)

	return ExecuteWithErrorLogging(ctx, procedureName, func() error {
		rows, err := GetDB().WithContext(ctx).Raw(query, values...).Rows()
		if err != nil {
			return err
		}
		defer rows.Close()

		if rows.Next() {
			columns, err := rows.Columns()
			if err != nil {
				return err
			}

			scanDest := make([]interface{}, len(columns))
			for i, col := range columns {
				if dest, ok := outParams[col]; ok {
					scanDest[i] = dest
				} else {
					var dummy interface{}
					scanDest[i] = &dummy
				}
			}
			return rows.Scan(scanDest...)
		}
		return nil
	}, ParamsToMap(orderedParams))
}

// CallTenantProcedureWithMultipleResults is the tenant-scoped variant of CallProcedureWithMultipleResults.
func CallTenantProcedureWithMultipleResults(ctx context.Context, procedureName string, params interface{}, outParams map[string]interface{}) error {
	schema, err := GetSchemaFromContext(ctx)
	if err != nil {
		return err
	}
	return CallProcedureWithMultipleResults(ctx, schema+"."+procedureName, params, outParams)
}

// HashFile computes the SHA-256 hash of a file
func HashFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// ProcessDirectory recursively processes a directory and collects file paths
// that match the specified extensions
func ProcessDirectory(directory string, extensions []string) ([]string, error) {
	var files []string

	err := filepath.Walk(directory, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			ext := filepath.Ext(path)
			for _, validExt := range extensions {
				if ext == validExt {
					files = append(files, path)
					break
				}
			}
		}

		return nil
	})

	return files, err
}

// LogDatabaseError logs database errors with context information
func LogDatabaseError(ctx context.Context, operation string, err error, params map[string]interface{}) {
	// Get tenant schema if available
	schema, _ := GetSchemaFromContext(ctx)

	// Log the error with tenant context
	fmt.Printf("Database error in %s (schema: %s): %v\nParams: %v\n",
		operation, schema, scrubKeyMaterial(err, params), redactLoggedParams(params))

	//TODO: Here add additional logging to a file or database
}

// redactedLogParams are parameter names whose values never reach the logs (document storage keys
// and file names identify a person's file).
var redactedLogParams = map[string]bool{"p_storage_key": true, "p_file_name": true, ParamEncryptionKey: true, ParamEncryptionIV: true}

// redactLoggedParams returns params with the redactedLogParams values replaced by "[redacted]".
// The input map is not changed; it is returned as is when nothing needs redacting.
func redactLoggedParams(params map[string]interface{}) map[string]interface{} {
	needs := false
	for k := range params {
		if redactedLogParams[k] {
			needs = true
			break
		}
	}
	if !needs {
		return params
	}
	out := make(map[string]interface{}, len(params))
	for k, v := range params {
		if redactedLogParams[k] {
			out[k] = "[redacted]"
		} else {
			out[k] = v
		}
	}
	return out
}

// ExecuteWithErrorLogging wraps a database call with error logging
func ExecuteWithErrorLogging(ctx context.Context, operation string, action func() error, params map[string]interface{}) error {
	err := action()
	if err != nil {
		LogDatabaseError(ctx, operation, err, params)
		return err
	}
	return nil
}

// GetParamPlaceholders is a utility function that returns placeholders for SQL parameters
func GetParamPlaceholders(params map[string]interface{}) (string, []interface{}) {
	return buildPlaceholders(params)
}

// EnsureSchemaVersionTableExists creates the schema version tracking table if it doesn't exist
func EnsureSchemaVersionTableExists(tx *gorm.DB) error {
	query := `
		CREATE TABLE IF NOT EXISTS public.schema_version (
			scriptname VARCHAR(255),
			scripthash VARCHAR(64),
			schema_name VARCHAR(64),
			applied TIMESTAMP
		);
	`
	return tx.Exec(query).Error
}

// ScriptExecuted checks if a script has already been executed based on its hash and schema
func ScriptExecuted(tx *gorm.DB, scriptHash string, schemaName string) (bool, error) {
	var count int64
	query := "SELECT COUNT(*) FROM public.schema_version WHERE scripthash = ? AND schema_name = ?"
	err := tx.Raw(query, scriptHash, schemaName).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// RecordScriptExecution records that a script has been executed for a specific schema
func RecordScriptExecution(tx *gorm.DB, scriptName, scriptHash string, schemaName string) error {
	query := "INSERT INTO public.schema_version (scriptname, scripthash, schema_name, applied) VALUES (?, ?, ?, NOW())"
	return tx.Exec(query, scriptName, scriptHash, schemaName).Error
}

// ExecuteWithTransaction executes a function within a database transaction
func ExecuteWithTransaction(action func(*gorm.DB) error) error {
	tx := GetDB().Begin()
	if tx.Error != nil {
		return tx.Error
	}

	if err := action(tx); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit().Error
}

// ReadSQLFile reads an SQL file and returns its contents as a string
func ReadSQLFile(filePath string) (string, error) {
	content, err := ioutil.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// ReadJSONFile reads a JSON file and unmarshals it into the provided interface
func ReadJSONFile(filePath string, target interface{}) error {
	content, err := ioutil.ReadFile(filePath)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, target)
}

// SortFilesByNumericPrefix sorts files by their numeric prefix, falling back
// to the full relative path so the result is a TOTAL order.
//
// The fallback is not cosmetic. Numeric prefixes are heavily duplicated across
// domain directories -- 50 tenant schema files share prefix 650, 11 share 350,
// 11 share 600 -- and the previous implementation compared prefixes only. Two
// files with equal prefixes therefore compared as "equal" in both directions,
// and because sort.Slice is not stable, their relative order was unspecified:
// it depended on the incoming slice arrangement, so merely adding or removing
// an unrelated file could silently reorder them. That is exactly how
// branch/350-tbl_branch.sql once ended up running after
// voucher_pricing/350-tbl_voucher_price_override.sql, whose foreign key then
// failed against a table that did not exist yet.
//
// Full paths are unique where basenames are not (350-tbl_branch.sql exists in
// more than one directory), so comparing them yields a total order and removes
// any dependence on sort stability. Note this buys determinism, not
// correctness: alphabetical-by-path is still arbitrary with respect to actual
// FK dependencies. The point is that a genuinely mis-ordered pair now fails
// identically every time instead of intermittently.
func SortFilesByNumericPrefix(files []string) []string {
	sort.SliceStable(files, func(i, j int) bool {
		prefixI := extractNumericPrefix(filepath.Base(files[i]))
		prefixJ := extractNumericPrefix(filepath.Base(files[j]))

		// Numbered files always precede unnumbered ones.
		if prefixI != -1 && prefixJ == -1 {
			return true
		}
		if prefixI == -1 && prefixJ != -1 {
			return false
		}

		// Both numbered and different: order by prefix.
		if prefixI != -1 && prefixI != prefixJ {
			return prefixI < prefixJ
		}

		// Equal prefixes, or both unnumbered: the full relative path decides.
		// ToSlash keeps the ordering identical across platforms.
		return filepath.ToSlash(files[i]) < filepath.ToSlash(files[j])
	})

	return files
}

// extractNumericPrefix extracts the numeric prefix from a filename
// For example, "001-file.sql" would return 1
func extractNumericPrefix(filename string) int {
	parts := strings.Split(filename, "-")
	if len(parts) < 2 {
		return -1
	}

	// Try to parse the prefix as an integer
	var prefix int
	_, err := fmt.Sscanf(parts[0], "%d", &prefix)
	if err != nil {
		return -1
	}

	return prefix
}

// scrubKeyMaterial returns the error text with any AES key or IV value (taken from the call's
// parameters or the loaded configuration) replaced by "[redacted]", as a last line of defence
// should a driver ever echo a bound value in its message. nil stays nil.
func scrubKeyMaterial(err error, params map[string]interface{}) interface{} {
	if err == nil {
		return nil
	}
	msg := err.Error()
	secrets := []string{EncryptionConfig.SecretKey, EncryptionConfig.SecretIV}
	for _, name := range []string{ParamEncryptionKey, ParamEncryptionIV} {
		if v, ok := params[name].(string); ok {
			secrets = append(secrets, v)
		}
	}
	for _, s := range secrets {
		if len(s) >= 4 {
			msg = strings.ReplaceAll(msg, s, "[redacted]")
		}
	}
	return msg
}
