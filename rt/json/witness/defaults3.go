// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness

// The feature values of the JsonMapper Spring Boot 4.0 builds (Jackson
// 3) when no spring.jackson.* property is set, as recorded by the
// recorder (rt/json/testdata/fixtures/boot-4.0/default/witness-json.json).
// Jackson 3 moved the date and enum settings to DateTimeFeature and
// EnumFeature and split the stream features by format; the witness
// records them under "dateTime", "enumFeatures", "generator"
// (StreamWriteFeature and JsonWriteFeature) and "parser"
// (StreamReadFeature and JsonReadFeature).

var boot4Serialization = map[string]bool{
	"CLOSE_CLOSEABLE":                       false,
	"EAGER_SERIALIZER_FETCH":                true,
	"FAIL_ON_EMPTY_BEANS":                   false,
	"FAIL_ON_ORDER_MAP_BY_INCOMPARABLE_KEY": false,
	"FAIL_ON_SELF_REFERENCES":               true,
	"FAIL_ON_UNWRAPPED_TYPE_IDENTIFIERS":    true,
	"FLUSH_AFTER_WRITE_VALUE":               true,
	"INDENT_OUTPUT":                         false,
	"ORDER_MAP_ENTRIES_BY_KEYS":             false,
	"USE_EQUALITY_FOR_OBJECT_ID":            false,
	"WRAP_EXCEPTIONS":                       true,
	"WRAP_ROOT_VALUE":                       false,
	"WRITE_CHAR_ARRAYS_AS_JSON_ARRAYS":      false,
	"WRITE_EMPTY_JSON_ARRAYS":               true,
	"WRITE_SELF_REFERENCES_AS_NULL":         false,
	"WRITE_SINGLE_ELEM_ARRAYS_UNWRAPPED":    false,
}

var boot4Deserialization = map[string]bool{
	"ACCEPT_EMPTY_ARRAY_AS_NULL_OBJECT":         false,
	"ACCEPT_EMPTY_STRING_AS_NULL_OBJECT":        false,
	"ACCEPT_FLOAT_AS_INT":                       true,
	"ACCEPT_SINGLE_VALUE_AS_ARRAY":              false,
	"EAGER_DESERIALIZER_FETCH":                  true,
	"FAIL_ON_IGNORED_PROPERTIES":                false,
	"FAIL_ON_INVALID_SUBTYPE":                   true,
	"FAIL_ON_MISSING_CREATOR_PROPERTIES":        false,
	"FAIL_ON_MISSING_EXTERNAL_TYPE_ID_PROPERTY": true,
	"FAIL_ON_NULL_CREATOR_PROPERTIES":           false,
	"FAIL_ON_NULL_FOR_PRIMITIVES":               true,
	"FAIL_ON_READING_DUP_TREE_KEY":              false,
	"FAIL_ON_SUBTYPE_CLASS_NOT_REGISTERED":      false,
	"FAIL_ON_TRAILING_TOKENS":                   true,
	"FAIL_ON_UNEXPECTED_VIEW_PROPERTIES":        false,
	"FAIL_ON_UNKNOWN_INJECT_VALUE":              true,
	"FAIL_ON_UNKNOWN_PROPERTIES":                false,
	"FAIL_ON_UNRESOLVED_OBJECT_IDS":             true,
	"UNWRAP_ROOT_VALUE":                         false,
	"UNWRAP_SINGLE_VALUE_ARRAYS":                false,
	"USE_BIG_DECIMAL_FOR_FLOATS":                false,
	"USE_BIG_INTEGER_FOR_INTS":                  false,
	"USE_JAVA_ARRAY_FOR_JSON_ARRAY":             false,
	"USE_LONG_FOR_INTS":                         false,
	"WRAP_EXCEPTIONS":                           true,
}

var boot4MapperFeatures = map[string]bool{
	"ACCEPT_CASE_INSENSITIVE_ENUMS":             false,
	"ACCEPT_CASE_INSENSITIVE_PROPERTIES":        false,
	"ACCEPT_CASE_INSENSITIVE_VALUES":            false,
	"ALLOW_COERCION_OF_SCALARS":                 true,
	"ALLOW_EXPLICIT_PROPERTY_RENAMING":          false,
	"ALLOW_FINAL_FIELDS_AS_MUTATORS":            false,
	"ALLOW_IS_GETTERS_FOR_NON_BOOLEAN":          false,
	"ALLOW_VOID_VALUED_PROPERTIES":              true,
	"APPLY_DEFAULT_VALUES":                      true,
	"CAN_OVERRIDE_ACCESS_MODIFIERS":             true,
	"DEFAULT_VIEW_INCLUSION":                    false,
	"DETECT_PARAMETER_NAMES":                    true,
	"FIX_FIELD_NAME_UPPER_CASE_PREFIX":          true,
	"IGNORE_MERGE_FOR_UNMERGEABLE":              true,
	"INFER_BUILDER_TYPE_BINDINGS":               true,
	"INFER_CREATOR_FROM_CONSTRUCTOR_PROPERTIES": true,
	"INFER_PROPERTY_MUTATORS":                   true,
	"INVERSE_READ_WRITE_ACCESS":                 false,
	"OVERRIDE_PUBLIC_ACCESS_MODIFIERS":          true,
	"PROPAGATE_TRANSIENT_MARKER":                false,
	"REQUIRE_SETTERS_FOR_GETTERS":               false,
	"REQUIRE_TYPE_ID_FOR_SUBTYPES":              true,
	"SORT_CREATOR_PROPERTIES_FIRST":             true,
	"SORT_PROPERTIES_ALPHABETICALLY":            true,
	"USE_ANNOTATIONS":                           true,
	"USE_BASE_TYPE_AS_DEFAULT_IMPL":             false,
	"USE_GETTERS_AS_SETTERS":                    false,
	"USE_STATIC_TYPING":                         false,
	"USE_WRAPPER_NAME_AS_PROPERTY_NAME":         false,
}

var boot4DateTime = map[string]bool{
	"ADJUST_DATES_TO_CONTEXT_TIME_ZONE":        true,
	"ALWAYS_ALLOW_STRINGIFIED_DATE_TIMESTAMPS": false,
	"NORMALIZE_DESERIALIZED_ZONE_ID":           true,
	"ONE_BASED_MONTHS":                         true,
	"READ_DATE_TIMESTAMPS_AS_NANOSECONDS":      true,
	"USE_TIME_ZONE_FOR_LENIENT_DATE_PARSING":   false,
	"WRITE_DATES_AS_TIMESTAMPS":                false,
	"WRITE_DATES_WITH_CONTEXT_TIME_ZONE":       true,
	"WRITE_DATES_WITH_ZONE_ID":                 false,
	"WRITE_DATE_KEYS_AS_TIMESTAMPS":            false,
	"WRITE_DATE_TIMESTAMPS_AS_NANOSECONDS":     true,
	"WRITE_DURATIONS_AS_TIMESTAMPS":            false,
}

var boot4Enum = map[string]bool{
	"FAIL_ON_NUMBERS_FOR_ENUMS":                    false,
	"READ_ENUMS_USING_TO_STRING":                   true,
	"READ_ENUM_KEYS_USING_INDEX":                   false,
	"READ_UNKNOWN_ENUM_VALUES_AS_NULL":             false,
	"READ_UNKNOWN_ENUM_VALUES_USING_DEFAULT_VALUE": false,
	"WRITE_ENUMS_TO_LOWERCASE":                     false,
	"WRITE_ENUMS_USING_INDEX":                      false,
	"WRITE_ENUMS_USING_TO_STRING":                  true,
	"WRITE_ENUM_KEYS_USING_INDEX":                  false,
}

var boot4Generator = map[string]bool{
	"AUTO_CLOSE_CONTENT":                 true,
	"AUTO_CLOSE_TARGET":                  true,
	"COMBINE_UNICODE_SURROGATES_IN_UTF8": true,
	"ESCAPE_FORWARD_SLASHES":             false,
	"ESCAPE_NON_ASCII":                   false,
	"FLUSH_PASSED_TO_STREAM":             true,
	"IGNORE_UNKNOWN":                     false,
	"QUOTE_PROPERTY_NAMES":               true,
	"STRICT_DUPLICATE_DETECTION":         false,
	"USE_FAST_DOUBLE_WRITER":             false,
	"WRITE_BIGDECIMAL_AS_PLAIN":          false,
	"WRITE_HEX_UPPER_CASE":               true,
	"WRITE_NAN_AS_STRINGS":               true,
	"WRITE_NUMBERS_AS_STRINGS":           false,
}

var boot4Parser = map[string]bool{
	"ALLOW_BACKSLASH_ESCAPING_ANY_CHARACTER":   false,
	"ALLOW_JAVA_COMMENTS":                      false,
	"ALLOW_LEADING_DECIMAL_POINT_FOR_NUMBERS":  false,
	"ALLOW_LEADING_PLUS_SIGN_FOR_NUMBERS":      false,
	"ALLOW_LEADING_ZEROS_FOR_NUMBERS":          false,
	"ALLOW_MISSING_VALUES":                     false,
	"ALLOW_NON_NUMERIC_NUMBERS":                false,
	"ALLOW_RS_CONTROL_CHAR":                    false,
	"ALLOW_SINGLE_QUOTES":                      false,
	"ALLOW_TRAILING_COMMA":                     false,
	"ALLOW_TRAILING_DECIMAL_POINT_FOR_NUMBERS": false,
	"ALLOW_UNESCAPED_CONTROL_CHARS":            false,
	"ALLOW_UNQUOTED_PROPERTY_NAMES":            false,
	"ALLOW_YAML_COMMENTS":                      false,
	"AUTO_CLOSE_SOURCE":                        true,
	"CLEAR_CURRENT_TOKEN_ON_CLOSE":             true,
	"IGNORE_UNDEFINED":                         false,
	"INCLUDE_SOURCE_IN_LOCATION":               false,
	"STRICT_DUPLICATE_DETECTION":               false,
	"USE_FAST_BIG_NUMBER_PARSER":               true,
	"USE_FAST_DOUBLE_PARSER":                   true,
}

// What Jackson 3.1 (Spring Boot 4.1 and 4.2) adds to those tables: nine
// features, with the values the default dump records
// (rt/json/testdata/fixtures/boot-4.2/default/witness-json.json). None of
// them is implemented: the default is what the dump holds for an
// application that sets nothing, and a value that differs is refused by
// name (witness.go, config).
var boot31Serialization = withFeatures(boot4Serialization, map[string]bool{
	"APPLY_JSON_INCLUDE_FOR_CONTAINERS": false,
})

var boot31Deserialization = withFeatures(boot4Deserialization, map[string]bool{
	"IGNORE_ABSTRACT_TYPES_FOR_DEDUCTION":   true,
	"USE_NULL_FOR_EMPTY_UNWRAPPED":          false,
	"USE_NULL_FOR_MISSING_REFERENCE_VALUES": false,
})

var boot31MapperFeatures = withFeatures(boot4MapperFeatures, map[string]bool{
	"INFER_RECORD_GETTERS_FROM_COMPONENTS_ONLY": false,
	"WRAPPERS_DEFAULT_TO_NULL":                  false,
})

var boot31DateTime = withFeatures(boot4DateTime, map[string]bool{
	"TRUNCATE_TO_MSECS_ON_READ":  false,
	"TRUNCATE_TO_MSECS_ON_WRITE": false,
	"WRITE_UTC_AS_OFFSET":        false,
})

// boot31MaxStringLength is StreamReadConstraints.getMaxStringLength() of
// the 3.1 mapper Boot builds (Jackson 3.0 had 20,000,000).
const boot31MaxStringLength = 100000000

func withFeatures(base, extra map[string]bool) map[string]bool {
	out := make(map[string]bool, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
