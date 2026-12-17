package dexlog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	MaxDexBytes = 128 << 20
	MaxFindings = 100

	funnel = "Lorg/microg/gms/common/QuietLog;"
)

var errMalformed = errors.New("malformed dex file")

type Report struct {
	Findings []string
	Funnel   bool
}

type image struct {
	raw                             []byte
	strings, types, fields, methods table
	classes                         table
}

type table struct {
	count, offset uint32
}

func Scan(raw []byte) (Report, error) {
	if len(raw) < 0x70 || len(raw) > MaxDexBytes || string(raw[:4]) != "dex\n" || string(raw[4:7]) > "040" {
		return Report{}, errMalformed
	}
	d := image{raw: raw}
	for _, part := range []struct {
		to     *table
		header uint64
		width  uint64
	}{{&d.strings, 0x38, 4}, {&d.types, 0x40, 4}, {&d.fields, 0x50, 8}, {&d.methods, 0x58, 8}, {&d.classes, 0x60, 32}} {
		count, _ := d.u32(part.header)
		offset, _ := d.u32(part.header + 4)
		if uint64(offset)+uint64(count)*part.width > uint64(len(raw)) {
			return Report{}, errMalformed
		}
		*part.to = table{count, offset}
	}

	methods, err := d.forbidden(d.methods, d.forbiddenMethod)
	if err != nil {
		return Report{}, err
	}
	fields, err := d.forbidden(d.fields, func(_ uint32, owner, name string) bool {
		return owner == "Ljava/lang/System;" && (name == "out" || name == "err")
	})
	if err != nil {
		return Report{}, err
	}

	var report Report
	budget := 16 * len(raw)
	for i := range d.classes.count {
		at := uint64(d.classes.offset) + uint64(i)*32
		index, _ := d.u32(at)
		data, _ := d.u32(at + 24)
		name, err := d.typeName(index)
		if err != nil {
			return Report{}, err
		}
		if name == funnel {
			report.Funnel = true
			continue
		}
		if data == 0 {
			continue
		}
		if err := d.scanClass(uint64(data), name, methods, fields, &report, &budget); err != nil {
			return Report{}, fmt.Errorf("class %d: %w", i, err)
		}
	}
	slices.Sort(report.Findings)
	report.Findings = slices.Compact(report.Findings)
	return report, nil
}

func (d image) forbiddenMethod(index uint32, owner, name string) bool {
	switch owner {
	case "Landroid/util/Log;":
		return slices.Contains([]string{"v", "d", "i", "w", "e", "wtf", "println"}, name)
	case "Ljava/util/logging/Logger;":
		return name == "getLogger" || name == "getAnonymousLogger" || name == "getGlobal"
	case "Ljava/util/logging/LogManager;":
		return name == "getLogger"
	case "Landroid/util/LogPrinter;":
		return name == "<init>"
	}
	return name == "printStackTrace" && d.takesNothing(index)
}

func (d image) forbidden(t table, match func(index uint32, owner, name string) bool) (map[uint32]string, error) {
	out := make(map[uint32]string)
	for i := range t.count {
		at := uint64(t.offset) + uint64(i)*8
		class, _ := d.u16(at)
		index, _ := d.u32(at + 4)
		owner, err := d.typeName(uint32(class))
		if err != nil {
			return nil, err
		}
		name, err := d.text(index)
		if err != nil {
			return nil, err
		}
		if match(i, owner, name) {
			out[i] = owner + "->" + name
		}
	}
	return out, nil
}

func (d image) scanClass(at uint64, class string, methods, fields map[uint32]string, report *Report, budget *int) error {
	var counts [4]uint32
	var err error
	for i := range counts {
		if counts[i], at, err = d.uleb(at); err != nil {
			return err
		}
	}
	for range uint64(counts[0]) + uint64(counts[1]) {
		for range 2 {
			if _, at, err = d.uleb(at); err != nil {
				return err
			}
		}
	}
	for range uint64(counts[2]) + uint64(counts[3]) {
		var code uint32
		for i := range 3 {
			var v uint32
			if v, at, err = d.uleb(at); err != nil {
				return err
			}
			if i == 2 {
				code = v
			}
		}
		if code == 0 {
			continue
		}
		if err := d.scanCode(uint64(code), class, methods, fields, report, budget); err != nil {
			return err
		}
	}
	return nil
}

func (d image) scanCode(at uint64, class string, methods, fields map[uint32]string, report *Report, budget *int) error {
	size, ok := d.u32(at + 12)
	at += 16
	if !ok || at+uint64(size)*2 > uint64(len(d.raw)) {
		return errMalformed
	}
	if *budget -= int(size) * 2; *budget < 0 {
		return errMalformed
	}
	for pc := uint64(0); pc < uint64(size); {
		unit, _ := d.u16(at + pc*2)
		op := byte(unit)
		index, _ := d.u16(at + pc*2 + 2)
		target := ""
		switch {
		case op >= 0x6e && op <= 0x72 || op >= 0x74 && op <= 0x78:
			target = methods[uint32(index)]
		case op == 0x62:
			target = fields[uint32(index)]
		}
		if target != "" && len(report.Findings) < MaxFindings {
			report.Findings = append(report.Findings, class+" uses "+target)
		}
		width := uint64(widths[op])
		if op == 0 && unit != 0 {
			a, _ := d.u16(at + pc*2 + 2)
			b, _ := d.u32(at + pc*2 + 4)
			switch unit {
			case 0x0100:
				width = uint64(a)*2 + 4
			case 0x0200:
				width = uint64(a)*4 + 2
			case 0x0300:
				width = (uint64(a)*uint64(b)+1)/2 + 4
			}
		}
		pc += width
	}
	return nil
}

func (d image) takesNothing(method uint32) bool {
	proto, _ := d.u16(uint64(d.methods.offset) + uint64(method)*8 + 2)
	protos, _ := d.u32(0x4c)
	parameters, ok := d.u32(uint64(protos) + uint64(proto)*12 + 8)
	return ok && parameters == 0
}

func (d image) typeName(index uint32) (string, error) {
	if index >= d.types.count {
		return "", errMalformed
	}
	name, _ := d.u32(uint64(d.types.offset) + uint64(index)*4)
	return d.text(name)
}

func (d image) text(index uint32) (string, error) {
	if index >= d.strings.count {
		return "", errMalformed
	}
	offset, _ := d.u32(uint64(d.strings.offset) + uint64(index)*4)
	_, at, err := d.uleb(uint64(offset))
	if err != nil {
		return "", err
	}
	rest := d.raw[at:min(at+1024, uint64(len(d.raw)))]
	text, _, _ := strings.Cut(string(rest), "\x00")
	return text, nil
}

func (d image) u16(at uint64) (uint16, bool) {
	if at+2 > uint64(len(d.raw)) {
		return 0, false
	}
	return binary.LittleEndian.Uint16(d.raw[at:]), true
}

func (d image) u32(at uint64) (uint32, bool) {
	if at+4 > uint64(len(d.raw)) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(d.raw[at:]), true
}

func (d image) uleb(at uint64) (value uint32, next uint64, err error) {
	for shift := 0; shift < 35; shift += 7 {
		if at >= uint64(len(d.raw)) {
			return 0, 0, errMalformed
		}
		b := d.raw[at]
		at++
		value |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return value, at, nil
		}
	}
	return 0, 0, errMalformed
}

var widths = instructionWidths()

func instructionWidths() [256]uint8 {
	var w [256]uint8
	for i := range w {
		w[i] = 1
	}
	for _, r := range []struct {
		from, to int
		width    uint8
	}{
		{0x02, 0x02, 2},
		{0x03, 0x03, 3},
		{0x05, 0x05, 2},
		{0x06, 0x06, 3},
		{0x08, 0x08, 2},
		{0x09, 0x09, 3},
		{0x13, 0x13, 2},
		{0x14, 0x14, 3},
		{0x15, 0x16, 2},
		{0x17, 0x17, 3},
		{0x18, 0x18, 5},
		{0x19, 0x1a, 2},
		{0x1b, 0x1b, 3},
		{0x1c, 0x1c, 2},
		{0x1f, 0x20, 2},
		{0x22, 0x23, 2},
		{0x24, 0x26, 3},
		{0x29, 0x29, 2},
		{0x2a, 0x2c, 3},
		{0x2d, 0x3d, 2},
		{0x44, 0x6d, 2},
		{0x6e, 0x72, 3},
		{0x74, 0x78, 3},
		{0x90, 0xaf, 2},
		{0xd0, 0xe2, 2},
		{0xfa, 0xfb, 4},
		{0xfc, 0xfd, 3},
		{0xfe, 0xff, 2},
	} {
		for i := r.from; i <= r.to; i++ {
			w[i] = r.width
		}
	}
	return w
}
