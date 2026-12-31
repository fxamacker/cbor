// Copyright (c) Faye Amacker. All rights reserved.
// Licensed under the MIT License. See LICENSE in the project root for license information.

package cbor

import (
	"bytes"
	"math"
	"math/big"
	"reflect"
	"testing"
	"time"
)

func TestDecodeExtendedTime(t *testing.T) {
	testCases := []struct {
		name string
		data []byte // CBOR tag 1001 content
		want time.Time
	}{
		// Base time
		{
			name: "integer base time",
			data: mustHexDecode("a1011a6b49d200"), // {1: 1800000000}
			want: time.Unix(1800000000, 0),
		},
		{
			name: "max integer base time",
			data: mustHexDecode("a1011b7fffffffffffffff"), // {1: 9223372036854775807}
			want: time.Unix(math.MaxInt64, 0),
		},
		{
			name: "min integer base time",
			data: mustHexDecode("a1013b7fffffffffffffff"), // {1: -9223372036854775808}
			want: time.Unix(math.MinInt64, 0),
		},
		{
			name: "float base time",
			data: mustHexDecode("a101fb41d452d9ec200000"), // {1: 1363896240.5}
			want: time.Date(2013, 3, 21, 20, 4, 0, 500000000, time.UTC),
		},
		{
			name: "NaN base time",
			data: mustHexDecode("a101f97e00"), // {1: NaN}
			want: time.Time{},
		},
		{
			name: "infinity base time",
			data: mustHexDecode("a101f97c00"), // {1: Infinity}
			want: time.Time{},
		},

		// Fractions
		{
			name: "milliseconds",
			data: mustHexDecode("a2011a6b49d20022187b"), // {1: 1800000000, -3: 123}
			want: time.Unix(1800000000, 123000000),
		},
		{
			name: "microseconds",
			data: mustHexDecode("a2011a6b49d200251a0001e240"), // {1: 1800000000, -6: 123456}
			want: time.Unix(1800000000, 123456000),
		},
		{
			name: "nanoseconds",
			data: mustHexDecode("a2011a6b49d200281a075bcd15"), // {1: 1800000000, -9: 123456789}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "picoseconds are truncated",
			data: mustHexDecode("a2011a6b49d2002b1b0000001cbe991def"), // {1: 1800000000, -12: 123456789999}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "femtoseconds are truncated",
			data: mustHexDecode("a2011a6b49d2002e1b00007048861cf17f"), // {1: 1800000000, -15: 123456789999999}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "attoseconds are truncated",
			data: mustHexDecode("a2011a6b49d200311b01b69b4be10f5bff"), // {1: 1800000000, -18: 123456789999999999}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "fraction is added to negative base time",
			data: mustHexDecode("a20120281a1dcd6500"), // {1: -1, -9: 500000000}
			want: time.Date(1969, 12, 31, 23, 59, 59, 500000000, time.UTC),
		},
		{
			name: "fraction of more than 1 second",
			data: mustHexDecode("a20120221905dc"), // {1: -1, -3: 1500}
			want: time.Unix(0, 500000000),
		},
		{
			name: "max milliseconds",
			data: mustHexDecode("a20100221bffffffffffffffff"), // {1: 0, -3: 18446744073709551615}
			want: time.Unix(18446744073709551, 615000000),
		},
		{
			name: "max nanoseconds",
			data: mustHexDecode("a20100281bffffffffffffffff"), // {1: 0, -9: 18446744073709551615}
			want: time.Unix(18446744073, 709551615),
		},
		{
			name: "max attoseconds",
			data: mustHexDecode("a20100311bffffffffffffffff"), // {1: 0, -18: 18446744073709551615}
			want: time.Unix(18, 446744073),
		},
		{
			name: "sum of base time and fraction is max int64 seconds",
			data: mustHexDecode("a2011b7ffffffffffffffe281a3b9aca00"), // {1: 9223372036854775806, -9: 1000000000}
			want: time.Unix(math.MaxInt64, 0),
		},

		// Encoding variations
		{
			name: "fraction before base time",
			data: mustHexDecode("a2281a075bcd15011a6b49d200"), // {-9: 123456789, 1: 1800000000}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "indefinite-length map",
			data: mustHexDecode("bf011a6b49d200281a075bcd15ff"), // {_ 1: 1800000000, -9: 123456789}
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "integers and map head not in shortest form",
			data: mustHexDecode("b80218011b000000006b49d20038081b00000000075bcd15"), // {1: 1800000000, -9: 123456789}
			want: time.Unix(1800000000, 123456789),
		},

		// Examples in RFC 9581
		{
			name: "RFC 9581 figure 4 microsecond uncertainty",
			data: mustHexDecode("a3011a65313952251a000d534e26a20100251903e8"), // {1: 1697724754, -6: 873294, -7: {1: 0, -6: 1000}}
			want: time.Date(2023, 10, 19, 14, 12, 34, 873294000, time.UTC),
		},
		{
			name: "RFC 9581 figure 4 millisecond uncertainty",
			data: mustHexDecode("a3011a65313952251a000d534e26a201002201"), // {1: 1697724754, -6: 873294, -7: {1: 0, -3: 1}}
			want: time.Date(2023, 10, 19, 14, 12, 34, 873294000, time.UTC),
		},
		{
			name: "RFC 9581 figure 4 float uncertainty",
			data: mustHexDecode("a3011a65313952251a000d534e26a101fb3f50624dd2f1a9fc"), // {1: 1697724754, -6: 873294, -7: {1: 0.001}}
			want: time.Date(2023, 10, 19, 14, 12, 34, 873294000, time.UTC),
		},
		{
			name: "RFC 9581 section 3.7 time zone hint and suffix information",
			data: mustHexDecode("a3011a32b9e05d2973416d65726963612f4c6f735f416e67656c65732aa164752d636166686562726577"), // {1: 851042397, -10: "America/Los_Angeles", -11: {"u-ca": "hebrew"}}
			want: time.Date(1996, 12, 20, 0, 39, 57, 0, time.UTC),
		},

		// Timescale
		{
			name: "critical UTC timescale",
			data: mustHexDecode("a201000d00"), // {1: 0, 13: 0}
			want: time.Unix(0, 0),
		},
		{
			name: "elective UTC timescale",
			data: mustHexDecode("a201002c00"), // {1: 0, -13: 0}
			want: time.Unix(0, 0),
		},
		{
			name: "legacy UTC timescale",
			data: mustHexDecode("a201002000"), // {1: 0, -1: 0}
			want: time.Unix(0, 0),
		},
		{
			name: "elective unknown timescale is ignored",
			data: mustHexDecode("a201002c02"), // {1: 0, -13: 2}
			want: time.Unix(0, 0),
		},
		{
			name: "elective experimental timescale is ignored",
			data: mustHexDecode("a201002c6178"), // {1: 0, -13: "x"}
			want: time.Unix(0, 0),
		},

		// Elective information
		{
			name: "clock quality is ignored",
			data: mustHexDecode("a5011a6b49d20021062318202419ffff27a10101"), // {1: 1800000000, -2: 6, -4: 32, -5: 65535, -8: {1: 1}}
			want: time.Unix(1800000000, 0),
		},
		{
			name: "unknown elective keys are ignored",
			data: mustHexDecode("a3011a6b49d20038638201a1616141786178a1617901"), // {1: 1800000000, -100: [1, {"a": h'78'}], "x": {"y": 1}}
			want: time.Unix(1800000000, 0),
		},
		{
			name: "min negative integer key is ignored",
			data: mustHexDecode("a201003bffffffffffffffff00"), // {1: 0, -18446744073709551616: 0}
			want: time.Unix(0, 0),
		},
		{
			name: "values of unknown elective keys are not validated",
			data: mustHexDecode("a201003863c001"), // {1: 0, -100: 0(1)}
			want: time.Unix(0, 0),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tagged := append(mustHexDecode("d903e9"), tc.data...)

			for _, opt := range []struct {
				name string
				opts DecOptions
			}{
				{name: "DecTagIgnored", opts: DecOptions{TimeTag: DecTagIgnored}},
				{name: "DecTagOptional", opts: DecOptions{TimeTag: DecTagOptional}},
				{name: "DecTagRequired", opts: DecOptions{TimeTag: DecTagRequired}},
				{name: "DupMapKeyEnforcedAPF", opts: DecOptions{DupMapKey: DupMapKeyEnforcedAPF}},
				// ExtraDecErrorUnknownField is about struct fields, so it
				// doesn't affect elective keys of extended time.
				{name: "ExtraDecErrorUnknownField", opts: DecOptions{ExtraReturnErrors: ExtraDecErrorUnknownField}},
			} {
				t.Run(opt.name, func(t *testing.T) {
					dm := mustDecMode(t, opt.opts)

					got := time.Now()
					err := unmarshalWithDM(t, dm, tagged, &got)
					checkUnmarshalFunc(t, "dm.Unmarshal", got, err, tc.want, nonFloatEqual)
				})
			}
		})
	}
}

func TestDecodeExtendedTimeError(t *testing.T) {
	const errorPrefix = "cbor: cannot unmarshal map into Go value of type time.Time (extended time: "

	testCases := []struct {
		name         string
		data         []byte // CBOR tag 1001 content
		wantErrorMsg string
	}{
		// Missing or invalid base time
		{
			name:         "empty map",
			data:         mustHexDecode("a0"), // {}
			wantErrorMsg: errorPrefix + "missing base time key 1)",
		},
		{
			name:         "fraction without base time",
			data:         mustHexDecode("a12801"), // {-9: 1}
			wantErrorMsg: errorPrefix + "missing base time key 1)",
		},
		{
			name:         "text base time",
			data:         mustHexDecode("a101626869"), // {1: "hi"}
			wantErrorMsg: errorPrefix + "key 1 is of type UTF-8 text string, expect integer or floating-point number)",
		},
		{
			name:         "bignum base time",
			data:         mustHexDecode("a101c24101"), // {1: 2(h'01')}
			wantErrorMsg: errorPrefix + "key 1 is of type tag, expect integer or floating-point number)",
		},
		{
			name:         "null base time",
			data:         mustHexDecode("a101f6"), // {1: null}
			wantErrorMsg: "cbor: cannot unmarshal primitives into Go value of type time.Time",
		},
		{
			name:         "positive base time overflow",
			data:         mustHexDecode("a1011b8000000000000000"), // {1: 9223372036854775808}
			wantErrorMsg: "cbor: cannot unmarshal positive integer into Go value of type time.Time (9223372036854775808 overflows Go's int64)",
		},
		{
			name:         "negative base time overflow",
			data:         mustHexDecode("a1013b8000000000000000"), // {1: -9223372036854775809}
			wantErrorMsg: "cbor: cannot unmarshal negative integer into Go value of type time.Time (-9223372036854775809 overflows Go's int64)",
		},
		{
			name:         "float base time overflow",
			data:         mustHexDecode("a101fb7e37e43c8800759c"), // {1: 1.0e+300}
			wantErrorMsg: "cbor: cannot unmarshal primitives into Go value of type time.Time (1e+300 overflows Go's int64)",
		},

		// Unsigned integer keys that aren't supported
		{
			name:         "decimal fraction base time",
			data:         mustHexDecode("a104822005"), // {4: [-1, 5]}
			wantErrorMsg: errorPrefix + "unsupported key 4)",
		},
		{
			name:         "bigfloat base time",
			data:         mustHexDecode("a105822005"), // {5: [-1, 5]}
			wantErrorMsg: errorPrefix + "unsupported key 5)",
		},
		{
			name:         "critical time zone hint",
			data:         mustHexDecode("a201000a63555443"), // {1: 0, 10: "UTC"}
			wantErrorMsg: errorPrefix + "unsupported key 10)",
		},
		{
			name:         "critical suffix information",
			data:         mustHexDecode("a201000ba0"), // {1: 0, 11: {}}
			wantErrorMsg: errorPrefix + "unsupported key 11)",
		},
		{
			name:         "unassigned key 0",
			data:         mustHexDecode("a201000000"), // {1: 0, 0: 0}
			wantErrorMsg: errorPrefix + "unsupported key 0)",
		},
		{
			name:         "unassigned key 12",
			data:         mustHexDecode("a201000c00"), // {1: 0, 12: 0}
			wantErrorMsg: errorPrefix + "unsupported key 12)",
		},
		{
			name:         "max unsigned integer key",
			data:         mustHexDecode("a201001bffffffffffffffff00"), // {1: 0, 18446744073709551615: 0}
			wantErrorMsg: errorPrefix + "unsupported key 18446744073709551615)",
		},

		// Fractions
		{
			name:         "two fractions",
			data:         mustHexDecode("a3010022012801"), // {1: 0, -3: 1, -9: 1}
			wantErrorMsg: errorPrefix + "keys -3 and -9 are mutually exclusive)",
		},
		{
			name:         "fraction with float base time",
			data:         mustHexDecode("a201f93c002801"), // {1: 1.0, -9: 1}
			wantErrorMsg: errorPrefix + "key -9 requires integer base time)",
		},
		{
			name:         "fraction with NaN base time",
			data:         mustHexDecode("a2280101f97e00"), // {-9: 1, 1: NaN}
			wantErrorMsg: errorPrefix + "key -9 requires integer base time)",
		},
		{
			name:         "negative fraction",
			data:         mustHexDecode("a201002820"), // {1: 0, -9: -1}
			wantErrorMsg: errorPrefix + "key -9 is of type negative integer, expect positive integer)",
		},
		{
			name:         "float fraction",
			data:         mustHexDecode("a2010028f93c00"), // {1: 0, -9: 1.0}
			wantErrorMsg: errorPrefix + "key -9 is of type primitives, expect positive integer)",
		},
		{
			name:         "sum of base time and fraction overflow",
			data:         mustHexDecode("a2011b7fffffffffffffff281a3b9aca00"), // {1: 9223372036854775807, -9: 1000000000}
			wantErrorMsg: errorPrefix + "seconds overflows Go's int64)",
		},

		// Timescale
		{
			name:         "critical TAI timescale",
			data:         mustHexDecode("a201000d01"), // {1: 0, 13: 1}
			wantErrorMsg: errorPrefix + "unsupported timescale 1 in key 13)",
		},
		{
			name:         "critical unknown timescale",
			data:         mustHexDecode("a201000d02"), // {1: 0, 13: 2}
			wantErrorMsg: errorPrefix + "unsupported timescale 2 in key 13)",
		},
		{
			name:         "critical experimental timescale",
			data:         mustHexDecode("a201000d6178"), // {1: 0, 13: "x"}
			wantErrorMsg: errorPrefix + "unsupported timescale in key 13)",
		},
		{
			name:         "elective TAI timescale",
			data:         mustHexDecode("a201002c01"), // {1: 0, -13: 1}
			wantErrorMsg: errorPrefix + "unsupported timescale 1 in key -13)",
		},
		{
			name:         "legacy TAI timescale",
			data:         mustHexDecode("a201002001"), // {1: 0, -1: 1}
			wantErrorMsg: errorPrefix + "unsupported timescale 1 in key -1)",
		},
		{
			name:         "two timescales",
			data:         mustHexDecode("a301002c000d00"), // {1: 0, -13: 0, 13: 0}
			wantErrorMsg: errorPrefix + "keys -13 and 13 are mutually exclusive)",
		},

		// Key types
		{
			name:         "byte string key",
			data:         mustHexDecode("a20100410100"), // {1: 0, h'01': 0}
			wantErrorMsg: errorPrefix + "map key is of type byte string, expect integer or text string)",
		},
		{
			name:         "float key",
			data:         mustHexDecode("a1f93c0000"), // {1.0: 0}
			wantErrorMsg: errorPrefix + "map key is of type primitives, expect integer or text string)",
		},
		{
			name:         "tagged key",
			data:         mustHexDecode("a1c10100"), // {1(1): 0}
			wantErrorMsg: errorPrefix + "map key is of type tag, expect integer or text string)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tagged := append(mustHexDecode("d903e9"), tc.data...)

			for _, tagMode := range []struct {
				name string
				mode DecTagMode
			}{
				{name: "DecTagIgnored", mode: DecTagIgnored},
				{name: "DecTagOptional", mode: DecTagOptional},
				{name: "DecTagRequired", mode: DecTagRequired},
			} {
				t.Run(tagMode.name, func(t *testing.T) {
					dm := mustDecMode(t, DecOptions{TimeTag: tagMode.mode})

					// Destination isn't modified on error.
					unmodified := time.Unix(1, 1)
					got := unmodified
					err := unmarshalWithDM(t, dm, tagged, &got)
					checkUnmarshalErr[*UnmarshalTypeError](t, "dm.Unmarshal", got, err, unmodified, tc.wantErrorMsg)
				})
			}
		})
	}
}

func TestDecodeExtendedTimeInvalidUTF8Key(t *testing.T) {
	data := mustHexDecode("d903e9a2010061fe00") // 1001({1: 0, "\xfe": 0})

	var got time.Time
	err := unmarshal(t, data, &got)
	checkUnmarshalErr[*SemanticError](t, "Unmarshal", got, err, time.Time{}, "cbor: invalid UTF-8 string")

	dm := mustDecMode(t, DecOptions{UTF8: UTF8DecodeInvalid})
	err = unmarshalWithDM(t, dm, data, &got)
	checkUnmarshalFunc(t, "dm.Unmarshal", got, err, time.Unix(0, 0), nonFloatEqual)
}

func TestDecodeExtendedTimeDupMapKey(t *testing.T) {
	minNegativeInt := new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 64)) // -18446744073709551616

	testCases := []struct {
		name      string
		data      []byte
		wantQuiet time.Time // DupMapKeyQuiet uses the first value
		wantError DupMapKeyError
	}{
		{
			name:      "base time",
			data:      mustHexDecode("a201010102"), // {1: 1, 1: 2}
			wantQuiet: time.Unix(1, 0),
			wantError: DupMapKeyError{Key: int64(1), Index: 1},
		},
		{
			name:      "fraction",
			data:      mustHexDecode("a3010128012802"), // {1: 1, -9: 1, -9: 2}
			wantQuiet: time.Unix(1, 1),
			wantError: DupMapKeyError{Key: int64(-9), Index: 2},
		},
		{
			name:      "timescale",
			data:      mustHexDecode("a301012c002c00"), // {1: 1, -13: 0, -13: 0}
			wantQuiet: time.Unix(1, 0),
			wantError: DupMapKeyError{Key: int64(-13), Index: 2},
		},
		{
			name:      "ignored negative integer key",
			data:      mustHexDecode("a42105010121062100"), // {-2: 5, 1: 1, -2: 6, -2: 0}
			wantQuiet: time.Unix(1, 0),
			wantError: DupMapKeyError{Key: int64(-2), Index: 2},
		},
		{
			name:      "ignored negative integer key that overflows int64",
			data:      mustHexDecode("a301013bffffffffffffffff003bffffffffffffffff00"), // {1: 1, -18446744073709551616: 0, -18446744073709551616: 0}
			wantQuiet: time.Unix(1, 0),
			wantError: DupMapKeyError{Key: minNegativeInt, Index: 2},
		},
		{
			name:      "ignored text string key",
			data:      mustHexDecode("bf01016178006161006178010102ff"), // {_ 1: 1, "x": 0, "a": 0, "x": 1, 1: 2}
			wantQuiet: time.Unix(1, 0),
			wantError: DupMapKeyError{Key: "x", Index: 3},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var got time.Time
			err := unmarshal(t, tc.data, &got)
			checkUnmarshalFunc(t, "Unmarshal", got, err, tc.wantQuiet, nonFloatEqual)

			dm := mustDecMode(t, DecOptions{DupMapKey: DupMapKeyEnforcedAPF})
			got = time.Time{}
			err = unmarshalWithDM(t, dm, tc.data, &got)
			checkUnmarshalErr[*DupMapKeyError](t, "dm.Unmarshal", got, err, time.Time{}, tc.wantError.Error())
		})
	}

	t.Run("different keys", func(t *testing.T) {
		// {1: 1, -2: 0, "x": 0, -3: 1, -18446744073709551616: 0, "-18446744073709551616": 0}
		data := mustHexDecode("a60101210061780022013bffffffffffffffff00752d313834343637343430373337303935353136313600")

		dm := mustDecMode(t, DecOptions{DupMapKey: DupMapKeyEnforcedAPF})
		var got time.Time
		err := unmarshalWithDM(t, dm, data, &got)
		checkUnmarshalFunc(t, "dm.Unmarshal", got, err, time.Unix(1, 1000000), nonFloatEqual)
	})
}

func TestDecodeExtendedTimeTagOption(t *testing.T) {
	const wrongTagErrorMsg = "cbor: wrong tag number for time.Time, got 1000, expect 0, 1 or 1001"

	unmodified := time.Unix(1, 1)
	want := time.Unix(1800000000, 123456789)
	wantSeconds := time.Unix(1800000000, 0)

	type result struct {
		want         time.Time
		wantErrorMsg string
	}

	testCases := []struct {
		name     string
		data     []byte
		ignored  result
		optional result
		required result
	}{
		{
			name:     "map in tag 1001",
			data:     mustHexDecode("d903e9a2011a6b49d200281a075bcd15"), // 1001({1: 1800000000, -9: 123456789})
			ignored:  result{want: want},
			optional: result{want: want},
			required: result{want: want},
		},
		{
			name:     "untagged map",
			data:     mustHexDecode("a2011a6b49d200281a075bcd15"), // {1: 1800000000, -9: 123456789}
			ignored:  result{want: want},
			optional: result{want: want},
			required: result{want: unmodified, wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (expect CBOR tag value)"},
		},
		{
			name:     "map in other tag",
			data:     mustHexDecode("d903e8a2011a6b49d200281a075bcd15"), // 1000({1: 1800000000, -9: 123456789})
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (expect map in CBOR tag 1001, got tag 1000)"},
			optional: result{want: unmodified, wantErrorMsg: wrongTagErrorMsg},
			required: result{want: unmodified, wantErrorMsg: wrongTagErrorMsg},
		},
		{
			// RFC 9581 specifies the same map for duration (tag 1002), which isn't time.
			name:     "duration",
			data:     mustHexDecode("d903eaa10105"), // 1002({1: 5})
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (expect map in CBOR tag 1001, got tag 1002)"},
			optional: result{want: unmodified, wantErrorMsg: "cbor: wrong tag number for time.Time, got 1002, expect 0, 1 or 1001"},
			required: result{want: unmodified, wantErrorMsg: "cbor: wrong tag number for time.Time, got 1002, expect 0, 1 or 1001"},
		},
		{
			name:     "duration in tag 1001",
			data:     mustHexDecode("d903e9d903eaa10105"), // 1001(1002({1: 5}))
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (expect map in CBOR tag 1001, got tag 1002)"},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got tag"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got tag"},
		},
		{
			name:     "tag 1001 in other tag",
			data:     mustHexDecode("d903e8d903e9a2011a6b49d200281a075bcd15"), // 1000(1001({1: 1800000000, -9: 123456789}))
			ignored:  result{want: want},
			optional: result{want: unmodified, wantErrorMsg: wrongTagErrorMsg},
			required: result{want: unmodified, wantErrorMsg: wrongTagErrorMsg},
		},
		{
			name:     "map in tag 0",
			data:     mustHexDecode("c0a10100"), // 0({1: 0})
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: tag number 0 must be followed by text string, got map"},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 0 must be followed by text string, got map"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 0 must be followed by text string, got map"},
		},
		{
			name:     "map in tag 1",
			data:     mustHexDecode("c1a10100"), // 1({1: 0})
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: tag number 1 must be followed by integer or floating-point number, got map"},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 1 must be followed by integer or floating-point number, got map"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 1 must be followed by integer or floating-point number, got map"},
		},
		{
			name:     "map in tag 2",
			data:     mustHexDecode("c2a10100"), // 2({1: 0})
			ignored:  result{want: unmodified, wantErrorMsg: "cbor: tag number 2 or 3 must be followed by byte string, got map"},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 2 or 3 must be followed by byte string, got map"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 2 or 3 must be followed by byte string, got map"},
		},
		{
			name:     "integer in tag 1001",
			data:     mustHexDecode("d903e91a6b49d200"), // 1001(1800000000)
			ignored:  result{want: wantSeconds},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got positive integer"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got positive integer"},
		},
		{
			name:     "text string in tag 1001",
			data:     mustHexDecode("d903e974323032372d30312d31355430383a30303a30305a"), // 1001("2027-01-15T08:00:00Z")
			ignored:  result{want: wantSeconds},
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got UTF-8 text string"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got UTF-8 text string"},
		},
		{
			name:     "null in tag 1001",
			data:     mustHexDecode("d903e9f6"), // 1001(null)
			ignored:  result{want: unmodified},  // no-op in DecTagIgnored
			optional: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got primitives"},
			required: result{want: unmodified, wantErrorMsg: "cbor: tag number 1001 must be followed by map, got primitives"},
		},
	}

	for _, tc := range testCases {
		for _, tagMode := range []struct {
			name   string
			mode   DecTagMode
			result result
		}{
			{name: "DecTagIgnored", mode: DecTagIgnored, result: tc.ignored},
			{name: "DecTagOptional", mode: DecTagOptional, result: tc.optional},
			{name: "DecTagRequired", mode: DecTagRequired, result: tc.required},
		} {
			for _, prefix := range []struct {
				name string
				data []byte
			}{
				{name: ""},
				{name: " in self-described CBOR tag", data: mustHexDecode("d9d9f7")},
			} {
				t.Run(tc.name+prefix.name+" with "+tagMode.name, func(t *testing.T) {
					dm := mustDecMode(t, DecOptions{TimeTag: tagMode.mode})
					data := append(bytes.Clone(prefix.data), tc.data...)

					got := unmodified
					err := unmarshalWithDM(t, dm, data, &got)
					checkUnmarshalCaseFunc[error](t, "dm.Unmarshal", got, err, tagMode.result.want, tagMode.result.wantErrorMsg != "", tagMode.result.wantErrorMsg, nonFloatEqual)
				})
			}
		}
	}
}

func TestDecodeExtendedTimeStreaming(t *testing.T) {
	// Decoder continues with the next data item after invalid extended time.
	testCases := []struct {
		data         []byte
		want         time.Time
		wantErrorMsg string
	}{
		{
			data: mustHexDecode("d903e9a2011a6b49d200281a075bcd15"), // 1001({1: 1800000000, -9: 123456789})
			want: time.Unix(1800000000, 123456789),
		},
		{
			data:         mustHexDecode("d903e9bf048220050100ff"), // 1001({_ 4: [-1, 5], 1: 0})
			wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (extended time: unsupported key 4)",
		},
		{
			data: mustHexDecode("d903e9a10101"), // 1001({1: 1})
			want: time.Unix(1, 0),
		},
		{
			data:         mustHexDecode("d903e9820102"), // 1001([1, 2])
			wantErrorMsg: "cbor: tag number 1001 must be followed by map, got array",
		},
		{
			data: mustHexDecode("c102"), // 1(2)
			want: time.Unix(2, 0),
		},
	}

	var data []byte
	for _, tc := range testCases {
		data = append(data, tc.data...)
	}

	dm := mustDecMode(t, DecOptions{TimeTag: DecTagRequired})
	dec := dm.NewDecoder(bytes.NewReader(data))
	for _, tc := range testCases {
		var got time.Time
		err := dec.Decode(&got)
		checkUnmarshalCaseFunc[error](t, "Decoder.Decode", got, err, tc.want, tc.wantErrorMsg != "", tc.wantErrorMsg, nonFloatEqual)
	}
	testDecoderEOF(t, dec)
}

func TestDecModeExtendedTimeTagToAny(t *testing.T) {
	data := mustHexDecode("d903e9a2011a6b49d200281a075bcd15") // 1001({1: 1800000000, -9: 123456789})
	content := map[any]any{uint64(1): uint64(1800000000), int64(-9): uint64(123456789)}

	testCases := []struct {
		name         string
		opts         DecOptions
		data         []byte
		want         any
		wantErrorMsg string
	}{
		// ExtendedTimeTagToTag
		{
			name: "default is Tag",
			opts: DecOptions{},
			data: data,
			want: Tag{Number: 1001, Content: content},
		},
		{
			name: "default is not affected by TimeTagToAny",
			opts: DecOptions{TimeTagToAny: TimeTagToRFC3339Nano},
			data: data,
			want: Tag{Number: 1001, Content: content},
		},
		{
			name: "default with UnrecognizedTagContentToAny is tag content",
			opts: DecOptions{UnrecognizedTagToAny: UnrecognizedTagContentToAny},
			data: data,
			want: content,
		},
		{
			name: "default doesn't validate tag content",
			opts: DecOptions{},
			data: mustHexDecode("d903e96178"), // 1001("x")
			want: Tag{Number: 1001, Content: "x"},
		},

		// ExtendedTimeTagToTime
		{
			name: "time.Time",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime},
			data: data,
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "time.Time is not affected by UnrecognizedTagToAny",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime, UnrecognizedTagToAny: UnrecognizedTagContentToAny},
			data: data,
			want: time.Unix(1800000000, 123456789),
		},
		{
			name: "RFC 3339 string",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime, TimeTagToAny: TimeTagToRFC3339},
			data: data,
			want: "2027-01-15T08:00:00Z",
		},
		{
			name: "RFC 3339 string with nanoseconds",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime, TimeTagToAny: TimeTagToRFC3339Nano},
			data: data,
			want: "2027-01-15T08:00:00.123456789Z",
		},
		{
			name: "nested in array and map",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime, TimeTagToAny: TimeTagToRFC3339Nano},
			data: mustHexDecode("82a16174d903e9a201002801d903e9a10101"), // [{"t": 1001({1: 0, -9: 1})}, 1001({1: 1})]
			want: []any{map[any]any{"t": "1970-01-01T00:00:00.000000001Z"}, "1970-01-01T00:00:01Z"},
		},
		{
			name: "untagged map is not time",
			opts: DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime},
			data: data[3:],
			want: content,
		},
		{
			name:         "year outside of range for RFC 3339",
			opts:         DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime, TimeTagToAny: TimeTagToRFC3339Nano},
			data:         mustHexDecode("d903e9a1011b0000003afff44180"), // 1001({1: 253402300800}), 10000-01-01T00:00:00Z
			wantErrorMsg: "cbor: decoded time cannot be represented in RFC3339 format with sub-second precision: Time.MarshalText: year outside of range [0,9999]",
		},
		{
			name:         "tag content is not map",
			opts:         DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime},
			data:         mustHexDecode("d903e96178"), // 1001("x")
			wantErrorMsg: "cbor: tag number 1001 must be followed by map, got UTF-8 text string",
		},
		{
			name:         "invalid extended time",
			opts:         DecOptions{ExtendedTimeTagToAny: ExtendedTimeTagToTime},
			data:         mustHexDecode("d903e9a201000d01"), // 1001({1: 0, 13: 1})
			wantErrorMsg: "cbor: cannot unmarshal map into Go value of type time.Time (extended time: unsupported timescale 1 in key 13)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dm := mustDecMode(t, tc.opts)

			var got any
			err := unmarshalWithDM(t, dm, tc.data, &got)
			checkUnmarshalCaseFunc[error](t, "dm.Unmarshal", got, err, tc.want, tc.wantErrorMsg != "", tc.wantErrorMsg, nonFloatEqual)
		})
	}
}

// TestExtendedTimeTagRegisteredInTagSet checks that decoding tag 1001 to time.Time doesn't
// affect user-defined types that are registered for tag 1001.
func TestExtendedTimeTagRegisteredInTagSet(t *testing.T) {
	type etime struct {
		Seconds     int64  `cbor:"1,keyasint"`
		Nanoseconds uint64 `cbor:"-9,keyasint"`
	}

	tags := NewTagSet()
	mustAddTag(t, tags, TagOptions{DecTag: DecTagRequired, EncTag: EncTagRequired}, reflect.TypeFor[etime](), 1001)
	em := mustEncModeWithTags(t, EncOptions{}, tags)
	dm := mustDecModeWithTags(t, DecOptions{}, tags)

	data := mustHexDecode("d903e9a2011a6b49d200281a075bcd15") // 1001({1: 1800000000, -9: 123456789})
	want := etime{Seconds: 1800000000, Nanoseconds: 123456789}
	testRoundTripCase(t, want, data, em, dm)

	var v any
	err := unmarshalWithDM(t, dm, data, &v)
	checkUnmarshal(t, "dm.Unmarshal", v, err, want)

	var tm time.Time
	err = unmarshalWithDM(t, dm, data, &tm)
	checkUnmarshalFunc(t, "dm.Unmarshal", tm, err, time.Unix(1800000000, 123456789), nonFloatEqual)
}
