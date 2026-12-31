// Copyright (c) Faye Amacker. All rights reserved.
// Licensed under the MIT License. See LICENSE in the project root for license information.

package cbor

import (
	"fmt"
	"math"
	"math/big"
	"time"
)

// Map keys of extended time (CBOR tag 1001) that affect the decoded time.Time, as
// specified by RFC 9581 section 3.  Unsigned integer keys are base time or critical, so
// they must be understood.  Other keys are elective, so they are ignored if they aren't
// understood.  0 isn't a key defined by RFC 9581, so it's used to represent no key.
const (
	extendedTimeKeyBaseTime          = 1
	extendedTimeKeyMilliseconds      = -3
	extendedTimeKeyMicroseconds      = -6
	extendedTimeKeyNanoseconds       = -9
	extendedTimeKeyPicoseconds       = -12
	extendedTimeKeyFemtoseconds      = -15
	extendedTimeKeyAttoseconds       = -18
	extendedTimeKeyTimescale         = -13
	extendedTimeKeyTimescaleLegacy   = -1
	extendedTimeKeyTimescaleCritical = 13
)

// Timescales specified by RFC 9581 section 3.4.
const (
	extendedTimeTimescaleUTC = 0
	extendedTimeTimescaleTAI = 1
)

// extendedTimeKey is a map key of extended time.
type extendedTimeKey struct {
	cborType cborType // positive integer, negative integer, or text string
	arg      uint64   // argument of integer key: n represents key n or key -1-n
	text     string   // text string key, only set if duplicate map keys are detected
}

// toInt64 returns the integer key, or 0 if the key isn't an integer that fits into int64.
func (k extendedTimeKey) toInt64() int64 {
	if k.cborType == cborTypeTextString || k.arg > math.MaxInt64 {
		return 0
	}
	if k.cborType == cborTypeNegativeInt {
		return int64(-1) ^ int64(k.arg)
	}
	return int64(k.arg)
}

// toAny returns the key as a Go value for use in errors.
func (k extendedTimeKey) toAny() any {
	if k.cborType == cborTypeTextString {
		return k.text
	}
	if k.arg > math.MaxInt64 {
		return setNegBigIntFromUint64(new(big.Int), k.arg)
	}
	return k.toInt64()
}

// extendedTime contains the map entries of extended time that affect the decoded
// time.Time.  Map entries can be in any order, so they are combined by toTime after all
// of them are parsed.
type extendedTime struct {
	baseTimeKey     int64     // 0 if absent
	baseTimeIsFloat bool      // selects floatTime instead of seconds
	seconds         int64     // integer base time
	floatTime       time.Time // floating-point base time
	fractionKey     int64     // 0 if absent
	fraction        uint64    // in the unit specified by fractionKey
	timescaleKey    int64     // 0 if absent
}

// has returns true if the value of the given non-zero key is already parsed.
func (et *extendedTime) has(key int64) bool {
	return key == et.baseTimeKey || key == et.fractionKey || key == et.timescaleKey
}

// toTime returns the time represented by the parsed map entries.
func (et *extendedTime) toTime() (time.Time, error) {
	if et.baseTimeKey == 0 {
		return time.Time{}, newExtendedTimeError("missing base time key 1")
	}

	if et.baseTimeIsFloat {
		if et.fractionKey != 0 {
			return time.Time{}, newExtendedTimeError(fmt.Sprintf("key %d requires integer base time", et.fractionKey))
		}
		return et.floatTime, nil
	}

	if et.fractionKey == 0 {
		tm := time.Unix(et.seconds, 0)
		return tm, nil
	}

	// RFC 9581 doesn't limit the fraction to less than 1 second.
	seconds, nanoseconds := splitExtendedTimeFraction(et.fraction, extendedTimeUnitsPerSecond(et.fractionKey))
	if et.seconds > math.MaxInt64-seconds {
		return time.Time{}, newExtendedTimeError("seconds overflows Go's int64")
	}
	tm := time.Unix(et.seconds+seconds, nanoseconds)
	return tm, nil
}

// extendedTimeUnitsPerSecond returns the number of units per second of the given
// fraction key, or 0 if key isn't a fraction key.
func extendedTimeUnitsPerSecond(key int64) uint64 {
	switch key {
	case extendedTimeKeyMilliseconds:
		return 1e3
	case extendedTimeKeyMicroseconds:
		return 1e6
	case extendedTimeKeyNanoseconds:
		return 1e9
	case extendedTimeKeyPicoseconds:
		return 1e12
	case extendedTimeKeyFemtoseconds:
		return 1e15
	case extendedTimeKeyAttoseconds:
		return 1e18
	default:
		return 0
	}
}

// splitExtendedTimeFraction splits fraction into seconds and nanoseconds.  Precision
// finer than 1 nanosecond is truncated because time.Time cannot represent it.
func splitExtendedTimeFraction(fraction, unitsPerSecond uint64) (seconds, nanoseconds int64) {
	const nanosecondsPerSecond = 1e9

	seconds = int64(fraction / unitsPerSecond) //nolint:gosec // unitsPerSecond is at least 1000
	remainder := fraction % unitsPerSecond
	if unitsPerSecond <= nanosecondsPerSecond {
		nanoseconds = int64(remainder * (nanosecondsPerSecond / unitsPerSecond)) //nolint:gosec // less than 1e9
	} else {
		nanoseconds = int64(remainder / (unitsPerSecond / nanosecondsPerSecond)) //nolint:gosec // less than 1e9
	}
	return seconds, nanoseconds
}

func newExtendedTimeError(msg string) *UnmarshalTypeError {
	return &UnmarshalTypeError{
		CBORType: cborTypeMap.String(),
		GoType:   typeTime.String(),
		errorMsg: "extended time: " + msg,
	}
}

// checkExtendedTimeTagContent returns an error if the next data item, the content of CBOR
// tag 1001, isn't a CBOR map.  It skips the data item if it returns an error.
//
// This isn't part of validBuiltinTag because tag 1001 can be decoded to types other than
// time.Time, including types registered in TagSet.
func (d *decoder) checkExtendedTimeTagContent() error {
	t := d.nextCBORType()
	if t == cborTypeMap {
		return nil
	}
	d.skip()
	return newInadmissibleTagContentTypeError(tagNumExtendedTime, "map", t.String())
}

// parseExtendedTime parses a CBOR map as extended time (CBOR tag 1001 content) specified
// by RFC 9581.  It assumes the next data item is a CBOR map.
func (d *decoder) parseExtendedTime() (time.Time, error) {
	if tm, ok := d.tryParseSecondsAndNanoseconds(); ok {
		return tm, nil
	}

	off := d.off

	et, err := d.parseExtendedTimeMap()
	if err != nil {
		// Parsing can stop anywhere inside the map, so skip the map from its start.
		d.off = off
		d.skip()
		return time.Time{}, err
	}
	return et.toTime()
}

// tryParseSecondsAndNanoseconds is a fast path for extended time in the format encoded by
// TimeRFC9581Nano: {1: integer seconds, -9: nanoseconds less than 1 second}.
// If the next data item is anything else, including invalid extended time, it returns
// false without moving the data offset, so the caller must use parseExtendedTimeMap.
// It assumes the next data item is a CBOR map.
func (d *decoder) tryParseSecondsAndNanoseconds() (time.Time, bool) {
	const (
		headMapWith2Pairs  = byte(cborTypeMap) | 2
		headBaseTimeKey    = byte(cborTypePositiveInt) | extendedTimeKeyBaseTime
		headNanosecondsKey = byte(cborTypeNegativeInt) | (-1 - extendedTimeKeyNanoseconds)
		maxNanoseconds     = 999999999
	)

	off := d.off

	// The data is well-formed, so a map with 2 pairs is followed by at least 4 bytes.
	if d.data[off] != headMapWith2Pairs || d.data[off+1] != headBaseTimeKey {
		return time.Time{}, false
	}
	d.off += 2

	baseTimeType := d.nextCBORType()
	if baseTimeType != cborTypePositiveInt && baseTimeType != cborTypeNegativeInt {
		d.off = off
		return time.Time{}, false
	}
	_, _, val := d.readHead()
	seconds, ok := toEpochSeconds(baseTimeType, val)
	if !ok || d.data[d.off] != headNanosecondsKey {
		d.off = off
		return time.Time{}, false
	}
	d.off++

	nanosecondsType, _, nanoseconds := d.readHead()
	if nanosecondsType != cborTypePositiveInt || nanoseconds > maxNanoseconds {
		d.off = off
		return time.Time{}, false
	}

	tm := time.Unix(seconds, int64(nanoseconds))
	return tm, true
}

// parseExtendedTimeMap parses the map entries of extended time.  If it returns an error,
// the data offset can be anywhere inside the map.
func (d *decoder) parseExtendedTimeMap() (extendedTime, error) {
	var et extendedTime

	// Keep track of ignored keys to detect duplicate map keys.
	var ignoredKeys map[extendedTimeKey]struct{}

	enforceDupMapKey := d.dm.dupMapKey == DupMapKeyEnforcedAPF

	_, _, val, indefiniteLength := d.readHeadWithIndefiniteLengthFlag()
	hasSize := !indefiniteLength
	count := int(val) //nolint:gosec

	for i := 0; (hasSize && i < count) || (!hasSize && !d.foundBreak()); i++ {
		key, err := d.parseExtendedTimeKey()
		if err != nil {
			return et, err
		}

		intKey := key.toInt64()
		understood := isUnderstoodExtendedTimeKey(intKey)

		dup := false
		if understood {
			dup = et.has(intKey)
		} else if enforceDupMapKey {
			_, dup = ignoredKeys[key]
			if ignoredKeys == nil {
				ignoredKeys = make(map[extendedTimeKey]struct{})
			}
			ignoredKeys[key] = struct{}{}
		}

		if dup && enforceDupMapKey {
			return et, &DupMapKeyError{key.toAny(), i}
		}
		if dup || !understood {
			d.skip() // Skip value
			continue
		}

		err = d.parseExtendedTimeValue(&et, intKey)
		if err != nil {
			return et, err
		}
	}

	return et, nil
}

// isUnderstoodExtendedTimeKey returns true if parseExtendedTimeValue supports the key.
func isUnderstoodExtendedTimeKey(key int64) bool {
	switch key {
	case extendedTimeKeyBaseTime,
		extendedTimeKeyTimescale,
		extendedTimeKeyTimescaleLegacy,
		extendedTimeKeyTimescaleCritical:
		return true
	default:
		return extendedTimeUnitsPerSecond(key) != 0
	}
}

// parseExtendedTimeKey parses a map key of extended time.  It returns an error if the
// key must be understood and isn't, or if the key isn't an integer or text string.
func (d *decoder) parseExtendedTimeKey() (extendedTimeKey, error) {
	t := d.nextCBORType()

	switch t {
	case cborTypePositiveInt:
		_, _, val := d.readHead()
		if val != extendedTimeKeyBaseTime && val != extendedTimeKeyTimescaleCritical {
			return extendedTimeKey{}, newExtendedTimeError(fmt.Sprintf("unsupported key %d", val))
		}
		return extendedTimeKey{cborType: t, arg: val}, nil

	case cborTypeNegativeInt:
		_, _, val := d.readHead()
		return extendedTimeKey{cborType: t, arg: val}, nil

	case cborTypeTextString:
		b, err := d.parseTextString()
		if err != nil {
			return extendedTimeKey{}, err
		}
		if d.dm.dupMapKey != DupMapKeyEnforcedAPF {
			// Text string keys are ignored, so they are only needed to detect duplicates.
			return extendedTimeKey{cborType: t}, nil
		}
		return extendedTimeKey{cborType: t, text: string(b)}, nil

	default:
		return extendedTimeKey{}, newExtendedTimeError("map key is of type " + t.String() + ", expect integer or text string")
	}
}

// parseExtendedTimeValue parses the map value of the given understood key into et.
func (d *decoder) parseExtendedTimeValue(et *extendedTime, key int64) error {
	switch key {
	case extendedTimeKeyBaseTime:
		et.baseTimeKey = key
		return d.parseExtendedTimeBaseTime(et)

	case extendedTimeKeyTimescale, extendedTimeKeyTimescaleLegacy, extendedTimeKeyTimescaleCritical:
		if et.timescaleKey != 0 {
			return newExtendedTimeError(fmt.Sprintf("keys %d and %d are mutually exclusive", et.timescaleKey, key))
		}
		et.timescaleKey = key
		return d.parseExtendedTimeTimescale(key)

	default: // Fraction keys
		if et.fractionKey != 0 {
			return newExtendedTimeError(fmt.Sprintf("keys %d and %d are mutually exclusive", et.fractionKey, key))
		}
		et.fractionKey = key
		return d.parseExtendedTimeFraction(et, key)
	}
}

// parseExtendedTimeBaseTime parses base time, which is the same data item as CBOR tag 1
// content.
func (d *decoder) parseExtendedTimeBaseTime(et *extendedTime) error {
	t := d.nextCBORType()

	switch t {
	case cborTypePositiveInt, cborTypeNegativeInt:
		_, _, val := d.readHead()
		seconds, ok := toEpochSeconds(t, val)
		if !ok {
			return newEpochSecondsOverflowError(t, val)
		}
		et.seconds = seconds
		return nil

	case cborTypePrimitives:
		et.baseTimeIsFloat = true
		return d.parseEpochFloat(&et.floatTime)

	default:
		return newExtendedTimeError("key 1 is of type " + t.String() + ", expect integer or floating-point number")
	}
}

func (d *decoder) parseExtendedTimeFraction(et *extendedTime, key int64) error {
	t := d.nextCBORType()
	if t != cborTypePositiveInt {
		return newExtendedTimeError(fmt.Sprintf("key %d is of type %s, expect positive integer", key, t.String()))
	}
	_, _, et.fraction = d.readHead()
	return nil
}

// parseExtendedTimeTimescale parses timescale.  It returns an error if the timescale is
// understood and isn't UTC, because time.Time cannot represent it.  It also returns an
// error if the timescale isn't understood and the key is critical.
func (d *decoder) parseExtendedTimeTimescale(key int64) error {
	if d.nextCBORType() != cborTypePositiveInt {
		if key == extendedTimeKeyTimescaleCritical {
			return newExtendedTimeError(fmt.Sprintf("unsupported timescale in key %d", key))
		}
		d.skip()
		return nil
	}

	_, _, timescale := d.readHead()
	if timescale == extendedTimeTimescaleUTC {
		return nil
	}
	if timescale == extendedTimeTimescaleTAI || key == extendedTimeKeyTimescaleCritical {
		return newExtendedTimeError(fmt.Sprintf("unsupported timescale %d in key %d", timescale, key))
	}
	return nil
}
