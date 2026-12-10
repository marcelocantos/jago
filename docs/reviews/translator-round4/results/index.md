# Outcomes by program

Counts are ordered match / refused / different / broken. Build failures, crashes and hangs are distinguished below. The JSON retains the original harness classification and both process streams. A source-refused main has no Go run.

| Set | Counts |
|---|---|
| [blind](blind.json.gz) | 0/0/1/0 |
| [challenge](challenge.json.gz) | 20/14/12/2 |
| [controls](controls.json.gz) | 6/0/0/0 |
| [deny21](deny21.json.gz) | 15/85/0/0 |
| [deny25](deny25.json.gz) | 0/4/0/0 |
| [hand](hand.json.gz) | 15/0/0/0 |
| [held21](held21.json.gz) | 41/1/0/0 |
| [parent-values](parent-values.json.gz) | 3/1/1/0 |
| [pollution](pollution.json.gz) | 2/0/0/0 |
| [prior-controls](prior-controls.json.gz) | 3/0/0/0 |
| [r2](r2.json.gz) | 31/5/9/0 |
| [r4reductions](r4reductions.json.gz) | 2/6/14/1 |
| [reductions](reductions.json.gz) | 1/0/0/0 |
| [removed](removed.json.gz) | 14/26/0/0 |
| [route-controls](route-controls.json.gz) | 2/4/3/2 |
| [routes](routes.json.gz) | 2/4/0/0 |
| [static](static.json.gz) | 0/74/0/0 |
| [unseen](unseen.json.gz) | 108/19/1/1 |

## blind

- **MISMATCH** — `empty_invoice`.

## challenge

- **MATCH** — `app_hashclass`, `array_bounds_set`, `array_null_first`, `cast_message`, `class_underscore`, `collection_contains`, `constant_interface`, `date_leap`, `finally_nested`, `format_hash`, `init_failure_cause`, `list_class`, `match_exception`, `polluted_compare`, `sorted_count`, `static_call_order`, `static_read_const`, `string_surrogate_index`, `uncaught`, `uri_opaque`.
- **REFUSED** — `boundary_clock`, `boundary_future`, `boundary_latch`, `boundary_lock`, `boundary_mathctx`, `boundary_props`, `boundary_sema`, `catch_assert`, `catch_deny`, `clock_generic`, `clock_list`, `clock_ref`, `reflect_dynamic`, `regex_unsupported`.
- **MISMATCH** — `array_empty`, `array_empty_clone`, `boundary_rules`, `clock_class`, `init_args_order`, `lambda_identity`, `nested_negative`, `object_print`, `rules_concat`, `same_equals`, `stack_deep`, `static_write_order`.
- **BUILD_FAILURE** — `char_identifier`, `combining_id`.

## controls

- **MATCH** — `alias_05`, `alias_08`, `alias_18`, `alias_25`, `alias_33`, `sam_f`.

## deny21

- **MATCH** — `reentrantreadwritelock_readlock_tostring_collection`, `reentrantreadwritelock_readlock_tostring_object`, `reentrantreadwritelock_readlock_tostring_reference`, `reentrantreadwritelock_writelock_tostring_collection`, `reentrantreadwritelock_writelock_tostring_object`, `reentrantreadwritelock_writelock_tostring_reference`, `zonerules_equals_collection`, `zonerules_equals_object`, `zonerules_equals_reference`, `zonerules_hashcode_collection`, `zonerules_hashcode_object`, `zonerules_hashcode_reference`, `zonerules_tostring_collection`, `zonerules_tostring_object`, `zonerules_tostring_reference`.
- **REFUSED** — `atomiclongarray_tostring_collection`, `atomiclongarray_tostring_direct`, `atomiclongarray_tostring_object`, `atomiclongarray_tostring_reference`, `clock_equals_collection`, `clock_equals_direct`, `clock_equals_object`, `clock_equals_reference`, `clock_hashcode_collection`, `clock_hashcode_direct`, `clock_hashcode_object`, `clock_hashcode_reference`, `completablefuture_tostring_collection`, `completablefuture_tostring_direct`, `completablefuture_tostring_object`, `completablefuture_tostring_reference`, `countdownlatch_tostring_collection`, `countdownlatch_tostring_direct`, `countdownlatch_tostring_object`, `countdownlatch_tostring_reference`, `forkjoinpool_tostring_collection`, `forkjoinpool_tostring_direct`, `forkjoinpool_tostring_object`, `forkjoinpool_tostring_reference`, `futuretask_tostring_collection`, `futuretask_tostring_direct`, `futuretask_tostring_object`, `futuretask_tostring_reference`, `mathcontext_hashcode_collection`, `mathcontext_hashcode_direct`, `mathcontext_hashcode_object`, `mathcontext_hashcode_reference`, `properties_equals_collection`, `properties_equals_direct`, `properties_equals_object`, `properties_equals_reference`, `properties_hashcode_collection`, `properties_hashcode_direct`, `properties_hashcode_object`, `properties_hashcode_reference`, `properties_tostring_collection`, `properties_tostring_direct`, `properties_tostring_object`, `properties_tostring_reference`, `reentrantlock_tostring_collection`, `reentrantlock_tostring_direct`, `reentrantlock_tostring_object`, `reentrantlock_tostring_reference`, `reentrantreadwritelock_readlock_tostring_direct`, `reentrantreadwritelock_tostring_collection`, `reentrantreadwritelock_tostring_direct`, `reentrantreadwritelock_tostring_object`, `reentrantreadwritelock_tostring_reference`, `reentrantreadwritelock_writelock_tostring_direct`, `securerandom_tostring_collection`, `securerandom_tostring_direct`, `securerandom_tostring_object`, `securerandom_tostring_reference`, `semaphore_tostring_collection`, `semaphore_tostring_direct`, `semaphore_tostring_object`, `semaphore_tostring_reference`, `stacktraceelement_equals_collection`, `stacktraceelement_equals_direct`, `stacktraceelement_equals_object`, `stacktraceelement_equals_reference`, `stacktraceelement_hashcode_collection`, `stacktraceelement_hashcode_direct`, `stacktraceelement_hashcode_object`, `stacktraceelement_hashcode_reference`, `stacktraceelement_tostring_collection`, `stacktraceelement_tostring_direct`, `stacktraceelement_tostring_object`, `stacktraceelement_tostring_reference`, `stringwriter_tostring_collection`, `stringwriter_tostring_direct`, `stringwriter_tostring_object`, `stringwriter_tostring_reference`, `thread_tostring_collection`, `thread_tostring_direct`, `thread_tostring_object`, `thread_tostring_reference`, `zonerules_equals_direct`, `zonerules_hashcode_direct`, `zonerules_tostring_direct`.

## deny25

- **REFUSED** — `scopedvalue_hashcode_collection`, `scopedvalue_hashcode_direct`, `scopedvalue_hashcode_object`, `scopedvalue_hashcode_reference`.

## hand

- **MATCH** — `regex_appendtail`, `regex_find_i`, `regex_flags`, `regex_hitend`, `regex_quote`, `regex_region`, `regex_reset`, `regex_result_group`, `regex_result_start`, `regex_start_named`, `uri_ascii`, `uri_compare`, `uri_equal`, `uri_hash`, `uri_norm`.

## held21

- **MATCH** — `anonymous_capture`, `boxed_conditional`, `concat_null`, `default_static`, `enum_body`, `eval_array_bounds`, `eval_array_null`, `eval_compound_byte`, `eval_compound_char`, `eval_shift_long`, `eval_unbox_arg`, `finally_break`, `finally_return`, `finally_throw`, `float_nancast`, `float_signedzero`, `generic_bridge`, `generic_pollution`, `init_ctor_dispatch`, `init_diamond`, `init_forward`, `init_static_qualifier`, `inner_capture`, `int_min_div`, `label_continue`, `latch_handoff`, `record_accessor`, `record_nested`, `regex_region`, `regex_split`, `regex_surrogate`, `regex_unicode`, `resource_suppressed`, `sealed_guard`, `service_money`, `service_sorted`, `service_time`, `switch_collision`, `switch_null`, `sync_reentrant`, `varargs_box`.
- **REFUSED** — `service_literal`.

## parent-values

- **MATCH** — `atomic_int_double`, `atomic_int_long`, `atomic_long_double`.
- **REFUSED** — `stats_stream`.
- **MISMATCH** — `atomic_long_long`.

## pollution

- **MATCH** — `max_raw`, `min_raw`.

## prior-controls

- **MATCH** — `r2_case_special`, `r2_cc_lock`, `r2_erasure_polluted`.

## r2

- **MATCH** — `r2_clinit_order`, `r2_col_aslist_mut`, `r2_col_failfast`, `r2_col_listof_copyof`, `r2_col_sublist_nest`, `r2_fmt_flags`, `r2_fmt_formattable`, `r2_fmt_index_bad`, `r2_model_lang`, `var1_clinit_order`, `var1_col_aslist_mut`, `var1_col_failfast`, `var1_col_listof_copyof`, `var1_col_sublist_nest`, `var1_fmt_flags`, `var1_fmt_formattable`, `var1_fmt_index_bad`, `var1_locale`, `var1_model_lang`, `var1_polluted`, `var2_clinit_order`, `var2_col_aslist_mut`, `var2_col_failfast`, `var2_col_listof_copyof`, `var2_col_sublist_nest`, `var2_fmt_flags`, `var2_fmt_formattable`, `var2_fmt_index_bad`, `var2_locale`, `var2_model_lang`, `var2_polluted`.
- **REFUSED** — `r2_time_pattern_opt`, `var1_fairness`, `var1_time_pattern_opt`, `var2_fairness`, `var2_time_pattern_opt`.
- **MISMATCH** — `r2_cc_chm`, `r2_erasure_varargs_heap`, `r2_math_sin_cos`, `var1_cc_chm`, `var1_erasure_varargs_heap`, `var1_math_sin_cos`, `var2_cc_chm`, `var2_erasure_varargs_heap`, `var2_math_sin_cos`.

## r4reductions

- **MATCH** — `fixedmapentries`, `raw_optional`.
- **REFUSED** — `regex_canon`, `regex_gbound`, `regex_literal`, `regex_x`, `rules_direct`, `unicode_replacement`.
- **MISMATCH** — `dimensions`, `equal_skip`, `readlock_bridge`, `rules_generic`, `rules_hash`, `rules_lambda`, `rules_map`, `rules_ref`, `simple_new`, `simple_store`, `typed_generator`, `typed_generator_error`, `window_class`, `writelock_bridge`.
- **CRASH** — `raw_empty_identity`.

## reductions

- **MATCH** — `tree_entry_type`.

## removed

- **MATCH** — `drop_01`, `drop_02`, `drop_03`, `drop_04`, `drop_05`, `drop_08`, `drop_18`, `drop_25`, `drop_26`, `drop_27`, `drop_28`, `drop_29`, `drop_30`, `drop_33`.
- **REFUSED** — `drop_06`, `drop_07`, `drop_09`, `drop_10`, `drop_11`, `drop_12`, `drop_13`, `drop_14`, `drop_15`, `drop_16`, `drop_17`, `drop_19`, `drop_20`, `drop_21`, `drop_22`, `drop_23`, `drop_24`, `drop_31`, `drop_32`, `drop_34`, `drop_35`, `drop_36`, `drop_37`, `drop_38`, `drop_39`, `drop_40`.

## route-controls

- **MATCH** — `formatter_date_menu`, `formatter_menu`.
- **REFUSED** — `future_collection`, `future_object`, `future_reference`, `stats_consumer`.
- **MISMATCH** — `atomic_parent`, `read_state`, `write_state`.
- **CRASH** — `array_key`, `array_key_get`.

## routes

- **MATCH** — `matchresult_inherited`, `number_widen`.
- **REFUSED** — `executor_lambda`, `executor_reference`, `semaphore_subclass`, `stage_default`.

## static

- **REFUSED** — `deny_arrayindexoutofboundsexception`, `deny_arraystoreexception`, `deny_assertionerror`, `deny_atomicboolean`, `deny_atomicinteger`, `deny_atomicintegerarray`, `deny_atomiclong`, `deny_atomiclongarray`, `deny_atomicreference`, `deny_biginteger`, `deny_cancellationexception`, `deny_charset`, `deny_classcastexception`, `deny_clonenotsupportedexception`, `deny_comparator`, `deny_completablefuture`, `deny_completionexception`, `deny_completionstage`, `deny_concurrentmodificationexception`, `deny_condition`, `deny_cyclicbarrier`, `deny_date`, `deny_dateformat`, `deny_doublepredicate`, `deny_enum`, `deny_error`, `deny_exception`, `deny_executionexception`, `deny_executor`, `deny_executors`, `deny_forkjoinpool`, `deny_futuretask`, `deny_illegalargumentexception`, `deny_illegalmonitorstateexception`, `deny_illegalthreadstateexception`, `deny_indexoutofboundsexception`, `deny_instant`, `deny_interruptedexception`, `deny_intsummarystatistics`, `deny_linkageerror`, `deny_list`, `deny_locale`, `deny_lock`, `deny_longadder`, `deny_matchresult`, `deny_mathcontext`, `deny_negativearraysizeexception`, `deny_noclassdeffounderror`, `deny_nosuchelementexception`, `deny_nullpointerexception`, `deny_numberformatexception`, `deny_pattern`, `deny_patternsyntaxexception`, `deny_printstream`, `deny_printwriter`, `deny_reentrantreadwritelock`, `deny_rejectedexecutionexception`, `deny_semaphore`, `deny_stackoverflowerror`, `deny_standardcharsets`, `deny_stream`, `deny_string`, `deny_stringindexoutofboundsexception`, `deny_stringwriter`, `deny_system`, `deny_thread`, `deny_threadlocal`, `deny_throwable`, `deny_timeoutexception`, `deny_timeunit`, `deny_uncheckedioexception`, `deny_unsupportedoperationexception`, `deny_urisyntaxexception`, `deny_writer`.

## unseen

- **MATCH** — `anonymous_super`, `array_add_null`, `array_assign_null`, `array_bad_add`, `array_bad_store`, `array_dimensions`, `array_index_rebind`, `arrays_fill`, `cause_once`, `close_chain`, `close_on_return`, `close_partial`, `concat_object_order`, `custom_exception`, `date_era`, `date_fraction`, `date_gap`, `date_period`, `decimal_carry`, `decimal_negative_scale`, `decimal_remainder`, `decimal_ulp`, `decimal_zero`, `duplicate`, `duration_round`, `enum_body`, `field_compound_null`, `field_set_null`, `finally_continue`, `finally_replace`, `finally_yield`, `float_fma`, `float_round`, `float_saturate`, `float_signedmin`, `float_unfused`, `format_badflag`, `format_badprecision`, `format_character`, `format_floating`, `format_general`, `format_hexfloat`, `format_integral`, `format_octal_big`, `format_relative`, `format_temporal`, `generic_bridge`, `generic_polluted`, `generic_wildcard`, `group`, `hash_array`, `hash_default`, `hash_resize`, `hash_strings`, `hash_tree`, `init_default`, `init_dispatch`, `init_error_twice`, `init_static_read`, `inner_capture`, `int_exact`, `int_floor`, `iter_cme`, `join`, `label_iter`, `linked_order`, `local_capture`, `long_rotate`, `merge`, `method_null_args`, `mixed_narrow`, `nested_shift`, `optional_flat`, `optional_lazy`, `partition`, `record_array`, `record_compact`, `record_nan`, `record_nested_guard`, `ref_array`, `ref_bound`, `ref_ctor`, `ref_default`, `ref_nullbound`, `ref_static`, `ref_unbound`, `sealed_switch`, `stack_finite`, `static_invoke`, `static_rebind`, `stream_elide`, `string_add_order`, `string_block`, `string_builder_reverse`, `string_compare`, `string_indent`, `string_mismatch`, `string_repeat`, `string_selfappend`, `string_sigma`, `string_switch`, `string_utf8`, `suppressed_self`, `sync_latch`, `tree_comparator`, `tree_null`, `wrap_backing`, `wrap_entry`.
- **REFUSED** — `array_generator`, `arrays_copy`, `charset`, `date_invalid`, `date_overlap`, `integer_bits`, `integer_division`, `integer_inverse`, `parallel`, `reflection_annotation`, `reflection_get`, `stream_close`, `string_builder_alias`, `string_identity`, `string_intern`, `string_surrogate`, `sync_semaphore`, `tee`, `text`.
- **MISMATCH** — `sync_scheduled`.
- **CRASH** — `sync_recursive`.
