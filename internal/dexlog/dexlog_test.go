package dexlog

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

type call struct {
	owner, name string
	field       bool
	arguments   bool
}

func dex(class string, prefix []uint16, calls ...call) []byte {
	var names []string
	index := func(list *[]string, s string) uint32 {
		if i := slices.Index(*list, s); i >= 0 {
			return uint32(i)
		}
		*list = append(*list, s)
		return uint32(len(*list) - 1)
	}
	le := binary.LittleEndian
	var types []string
	var methods, fields, code []byte
	for _, unit := range prefix {
		code = le.AppendUint16(code, unit)
	}
	self := index(&types, class)
	index(&names, class)
	for _, c := range calls {
		index(&names, c.owner)
		id := le.AppendUint16(nil, uint16(index(&types, c.owner)))
		if c.arguments {
			id = le.AppendUint16(id, 1)
		} else {
			id = le.AppendUint16(id, 0)
		}
		id = le.AppendUint32(id, index(&names, c.name))
		if c.field {
			code = le.AppendUint16(code, 0x62)
			code = le.AppendUint16(code, uint16(len(fields)/8))
			fields = append(fields, id...)
		} else {
			code = le.AppendUint16(code, 0x1071)
			code = le.AppendUint16(code, uint16(len(methods)/8))
			code = le.AppendUint16(code, 0)
			methods = append(methods, id...)
		}
	}
	code = le.AppendUint16(code, 0x0e)

	out := make([]byte, 0x70)
	copy(out, "dex\n035\x00")
	put := func(header int, count int, body []byte) {
		le.PutUint32(out[header:], uint32(count))
		le.PutUint32(out[header+4:], uint32(len(out)))
		out = append(out, body...)
	}
	stringIDs := len(out)
	put(0x38, len(names), make([]byte, 4*len(names)))
	var typeIDs []byte
	for _, t := range types {
		typeIDs = le.AppendUint32(typeIDs, uint32(slices.Index(names, t)))
	}
	put(0x40, len(types), typeIDs)
	protos := make([]byte, 24)
	protos[20] = 1
	put(0x48, 2, protos)
	put(0x50, len(fields)/8, fields)
	put(0x58, len(methods)/8, methods)
	classDef := len(out)
	put(0x60, 1, make([]byte, 32))
	le.PutUint32(out[classDef:], self)
	for i, s := range names {
		le.PutUint32(out[stringIDs+4*i:], uint32(len(out)))
		out = append(append(append(out, byte(len(s))), s...), 0)
	}
	codeAt := len(out)
	out = append(out, make([]byte, 12)...)
	out = le.AppendUint32(out, uint32(len(code)/2))
	out = append(out, code...)
	le.PutUint32(out[classDef+24:], uint32(len(out)))
	out = append(out, 0, 0, 1, 0, 0, 1, byte(codeAt&0x7f|0x80), byte(codeAt>>7&0x7f|0x80), byte(codeAt>>14))
	return out
}

func TestScan(t *testing.T) {
	log := call{owner: "Landroid/util/Log;", name: "d", arguments: true}
	message := "Lorg/microg/gms/gcm/McsOutputStream;"
	for name, tc := range map[string]struct {
		raw  []byte
		want []string
	}{
		"log":              {dex(message, nil, log), []string{message + " uses Landroid/util/Log;->d"}},
		"behind a switch":  {dex(message, []uint16{0x0100, 1, 0, 0, 0x1071, 0x1071}, log), []string{message + " uses Landroid/util/Log;->d"}},
		"behind an array":  {dex(message, []uint16{0x0300, 1, 3, 0, 0x1071, 0x1071}, log), []string{message + " uses Landroid/util/Log;->d"}},
		"standard output":  {dex(message, nil, call{owner: "Ljava/lang/System;", name: "out", field: true}), []string{message + " uses Ljava/lang/System;->out"}},
		"stack trace":      {dex(message, nil, call{owner: "Ljava/io/IOException;", name: "printStackTrace"}), []string{message + " uses Ljava/io/IOException;->printStackTrace"}},
		"trace to a file":  {dex(message, nil, call{owner: "Ljava/io/IOException;", name: "printStackTrace", arguments: true}), nil},
		"java logger":      {dex(message, nil, call{owner: "Ljava/util/logging/Logger;", name: "getLogger", arguments: true}), []string{message + " uses Ljava/util/logging/Logger;->getLogger"}},
		"global logger":    {dex(message, nil, call{owner: "Ljava/util/logging/Logger;", name: "getGlobal"}), []string{message + " uses Ljava/util/logging/Logger;->getGlobal"}},
		"log printer":      {dex(message, nil, call{owner: "Landroid/util/LogPrinter;", name: "<init>", arguments: true}), []string{message + " uses Landroid/util/LogPrinter;-><init>"}},
		"log manager":      {dex(message, nil, call{owner: "Ljava/util/logging/LogManager;", name: "getLogger", arguments: true}), []string{message + " uses Ljava/util/logging/LogManager;->getLogger"}},
		"harmless log use": {dex(message, nil, call{owner: "Landroid/util/Log;", name: "isLoggable", arguments: true}), nil},
		"own class":        {dex(message, nil, call{owner: "Lorg/example/Log;", name: "d", arguments: true}), nil},
		"funnel":           {dex(funnel, nil, log), nil},
		"funnel lookalike": {dex("Lorg/microg/gms/common/QuietLog$1;", nil, log), []string{"Lorg/microg/gms/common/QuietLog$1; uses Landroid/util/Log;->d"}},
	} {
		t.Run(name, func(t *testing.T) {
			report, err := Scan(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(report.Findings, tc.want) {
				t.Fatalf("findings %q, want %q", report.Findings, tc.want)
			}
			if report.Funnel != (name == "funnel") {
				t.Fatalf("funnel %v", report.Funnel)
			}
		})
	}
}

func TestScanRefusesDamage(t *testing.T) {
	good := dex("La;", nil, call{owner: "Landroid/util/Log;", name: "d", arguments: true})
	for n := range good {
		if _, err := Scan(good[:n]); err == nil {
			t.Fatalf("a file cut to %d of %d bytes was accepted", n, len(good))
		}
	}
	newer := []byte(strings.Replace(string(good), "dex\n035", "dex\n041", 1))
	if _, err := Scan(newer); err == nil {
		t.Fatal("an unknown dex version was accepted")
	}
}

func FuzzScan(f *testing.F) {
	f.Add(dex("La;", []uint16{0x0200, 1, 0, 0, 0, 0}, call{owner: "Landroid/util/Log;", name: "d", arguments: true}))
	f.Add([]byte("dex\n035\x00"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		report, err := Scan(raw)
		if err == nil && len(report.Findings) > MaxFindings {
			t.Fatalf("%d findings", len(report.Findings))
		}
	})
}
