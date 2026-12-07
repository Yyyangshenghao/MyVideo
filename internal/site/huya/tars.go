package huya

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// TARS is Tencent's tagged binary encoding, which Huya's wup.huya.com RPC
// (and its danmaku) speak. This is the part of it MyVideo needs.

const (
	tInt1 = iota
	tInt2
	tInt4
	tInt8
	tFloat
	tDouble
	tString1
	tString4
	tMap
	tList
	tStructBegin
	tStructEnd
	tZero
	tSimpleList
)

type tarsWriter struct{ bytes.Buffer }

func (w *tarsWriter) head(typ, tag int) {
	if tag < 15 {
		w.WriteByte(byte(tag<<4 | typ))
		return
	}
	w.WriteByte(byte(0xF0 | typ))
	w.WriteByte(byte(tag))
}

func (w *tarsWriter) int(v int64, tag int) {
	switch {
	case v == 0:
		w.head(tZero, tag)
	case v >= math.MinInt8 && v <= math.MaxInt8:
		w.head(tInt1, tag)
		w.WriteByte(byte(int8(v)))
	case v >= math.MinInt16 && v <= math.MaxInt16:
		w.head(tInt2, tag)
		binary.Write(&w.Buffer, binary.BigEndian, int16(v))
	case v >= math.MinInt32 && v <= math.MaxInt32:
		w.head(tInt4, tag)
		binary.Write(&w.Buffer, binary.BigEndian, int32(v))
	default:
		w.head(tInt8, tag)
		binary.Write(&w.Buffer, binary.BigEndian, v)
	}
}

func (w *tarsWriter) string(s string, tag int) {
	if len(s) <= 255 {
		w.head(tString1, tag)
		w.WriteByte(byte(len(s)))
	} else {
		w.head(tString4, tag)
		binary.Write(&w.Buffer, binary.BigEndian, uint32(len(s)))
	}
	w.WriteString(s)
}

func (w *tarsWriter) bytes(b []byte, tag int) {
	w.head(tSimpleList, tag)
	w.head(tInt1, 0)
	w.int(int64(len(b)), 0)
	w.Write(b)
}

func (w *tarsWriter) structure(tag int, fields func(*tarsWriter)) {
	w.head(tStructBegin, tag)
	fields(w)
	w.head(tStructEnd, 0)
}

// stringList writes a vector<string>.
func (w *tarsWriter) stringList(l []string, tag int) {
	w.head(tList, tag)
	w.int(int64(len(l)), 0)
	for _, s := range l {
		w.string(s, 0)
	}
}

// stringMap writes a map<string,string>.
func (w *tarsWriter) stringMap(m map[string]string, tag int) {
	w.head(tMap, tag)
	w.int(int64(len(m)), 0)
	for k, v := range m {
		w.string(k, 0)
		w.string(v, 1)
	}
}

// bytesMap writes a map<string,vector<byte>>.
func (w *tarsWriter) bytesMap(m map[string][]byte, tag int) {
	w.head(tMap, tag)
	w.int(int64(len(m)), 0)
	for k, v := range m {
		w.string(k, 0)
		w.bytes(v, 1)
	}
}

// tarsValue is a decoded value: int64, float64, string, []byte, tarsStruct,
// []tarsValue (a list) or []tarsPair (a map).
type tarsValue any

type tarsStruct map[int]tarsValue

type tarsPair struct{ Key, Value tarsValue }

type tarsReader struct {
	b   []byte
	pos int
}

var errTarsShort = errors.New("tars: short data")

func (r *tarsReader) need(n int) error {
	if n < 0 || r.pos+n > len(r.b) {
		return errTarsShort
	}
	return nil
}

func (r *tarsReader) head() (typ, tag int, err error) {
	if err = r.need(1); err != nil {
		return
	}
	b := r.b[r.pos]
	r.pos++
	typ, tag = int(b&0x0F), int(b>>4)
	if tag == 15 {
		if err = r.need(1); err != nil {
			return
		}
		tag = int(r.b[r.pos])
		r.pos++
	}
	return
}

func (r *tarsReader) intOf(typ int) (int64, error) {
	switch typ {
	case tZero:
		return 0, nil
	case tInt1:
		if err := r.need(1); err != nil {
			return 0, err
		}
		v := int8(r.b[r.pos])
		r.pos++
		return int64(v), nil
	case tInt2:
		if err := r.need(2); err != nil {
			return 0, err
		}
		v := int16(binary.BigEndian.Uint16(r.b[r.pos:]))
		r.pos += 2
		return int64(v), nil
	case tInt4:
		if err := r.need(4); err != nil {
			return 0, err
		}
		v := int32(binary.BigEndian.Uint32(r.b[r.pos:]))
		r.pos += 4
		return int64(v), nil
	case tInt8:
		if err := r.need(8); err != nil {
			return 0, err
		}
		v := int64(binary.BigEndian.Uint64(r.b[r.pos:]))
		r.pos += 8
		return v, nil
	}
	return 0, fmt.Errorf("tars: type %d is not an int", typ)
}

// length reads a size, which TARS writes as an int at tag 0.
func (r *tarsReader) length() (int, error) {
	typ, _, err := r.head()
	if err != nil {
		return 0, err
	}
	n, err := r.intOf(typ)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > int64(len(r.b)) {
		return 0, fmt.Errorf("tars: bad length %d", n)
	}
	return int(n), nil
}

// value reads the value of a field whose head was typ.
func (r *tarsReader) value(typ int) (tarsValue, error) {
	switch typ {
	case tZero, tInt1, tInt2, tInt4, tInt8:
		return r.intOf(typ)
	case tFloat:
		if err := r.need(4); err != nil {
			return nil, err
		}
		v := math.Float32frombits(binary.BigEndian.Uint32(r.b[r.pos:]))
		r.pos += 4
		return float64(v), nil
	case tDouble:
		if err := r.need(8); err != nil {
			return nil, err
		}
		v := math.Float64frombits(binary.BigEndian.Uint64(r.b[r.pos:]))
		r.pos += 8
		return v, nil
	case tString1, tString4:
		n := 0
		if typ == tString1 {
			if err := r.need(1); err != nil {
				return nil, err
			}
			n = int(r.b[r.pos])
			r.pos++
		} else {
			if err := r.need(4); err != nil {
				return nil, err
			}
			n = int(binary.BigEndian.Uint32(r.b[r.pos:]))
			r.pos += 4
		}
		if err := r.need(n); err != nil {
			return nil, err
		}
		s := string(r.b[r.pos : r.pos+n])
		r.pos += n
		return s, nil
	case tMap:
		n, err := r.length()
		if err != nil {
			return nil, err
		}
		out := make([]tarsPair, 0, min(n, 1024))
		for range n {
			kt, _, err := r.head()
			if err != nil {
				return nil, err
			}
			k, err := r.value(kt)
			if err != nil {
				return nil, err
			}
			vt, _, err := r.head()
			if err != nil {
				return nil, err
			}
			v, err := r.value(vt)
			if err != nil {
				return nil, err
			}
			out = append(out, tarsPair{k, v})
		}
		return out, nil
	case tList:
		n, err := r.length()
		if err != nil {
			return nil, err
		}
		out := make([]tarsValue, 0, min(n, 1024))
		for range n {
			t, _, err := r.head()
			if err != nil {
				return nil, err
			}
			v, err := r.value(t)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case tSimpleList:
		if _, _, err := r.head(); err != nil { // the element type, a byte
			return nil, err
		}
		n, err := r.length()
		if err != nil {
			return nil, err
		}
		if err := r.need(n); err != nil {
			return nil, err
		}
		b := append([]byte(nil), r.b[r.pos:r.pos+n]...)
		r.pos += n
		return b, nil
	case tStructBegin:
		return r.structFields()
	}
	return nil, fmt.Errorf("tars: unknown type %d", typ)
}

// structFields reads fields up to the struct's end, or the data's.
func (r *tarsReader) structFields() (tarsStruct, error) {
	out := tarsStruct{}
	for r.pos < len(r.b) {
		typ, tag, err := r.head()
		if err != nil {
			return nil, err
		}
		if typ == tStructEnd {
			return out, nil
		}
		v, err := r.value(typ)
		if err != nil {
			return nil, err
		}
		out[tag] = v
	}
	return out, nil
}

// decodeTars reads b as the fields of a struct.
func decodeTars(b []byte) (tarsStruct, error) {
	r := &tarsReader{b: b}
	return r.structFields()
}

func (s tarsStruct) str(tag int) string {
	v, _ := s[tag].(string)
	return v
}

func (s tarsStruct) int(tag int) int64 {
	v, _ := s[tag].(int64)
	return v
}

func (s tarsStruct) bytes(tag int) []byte {
	v, _ := s[tag].([]byte)
	return v
}

func (s tarsStruct) sub(tag int) tarsStruct {
	v, _ := s[tag].(tarsStruct)
	return v
}

// tupRequest builds a TUP3 request packet calling servant.fn with req as
// its "tReq", framed by its length.
func tupRequest(servant, fn string, req func(*tarsWriter)) []byte {
	var arg tarsWriter
	arg.structure(0, req)
	var buf tarsWriter
	buf.bytesMap(map[string][]byte{"tReq": arg.Bytes()}, 0)
	var p tarsWriter
	p.int(3, 1) // iVersion: TUP3
	p.int(0, 2) // cPacketType
	p.int(0, 3) // iMessageType
	p.int(0, 4) // iRequestId
	p.string(servant, 5)
	p.string(fn, 6)
	p.bytes(buf.Bytes(), 7)
	p.int(0, 8)
	p.stringMap(nil, 9)
	p.stringMap(nil, 10)
	out := make([]byte, 4, 4+p.Len())
	binary.BigEndian.PutUint32(out, uint32(4+p.Len()))
	return append(out, p.Bytes()...)
}

// tupResponse reads a TUP3 response: its return code (key "") and "tRsp".
func tupResponse(b []byte) (code int64, rsp tarsStruct, err error) {
	if len(b) < 4 {
		return 0, nil, errTarsShort
	}
	pkt, err := decodeTars(b[4:])
	if err != nil {
		return 0, nil, err
	}
	r := &tarsReader{b: pkt.bytes(7)}
	typ, _, err := r.head()
	if err != nil {
		return 0, nil, err
	}
	m, err := r.value(typ)
	if err != nil {
		return 0, nil, err
	}
	pairs, ok := m.([]tarsPair)
	if !ok {
		return 0, nil, fmt.Errorf("tars: response buffer is not a map")
	}
	for _, p := range pairs {
		k, _ := p.Key.(string)
		v, _ := p.Value.([]byte)
		inner := &tarsReader{b: v}
		t, _, err := inner.head()
		if err != nil {
			continue
		}
		val, err := inner.value(t)
		if err != nil {
			continue
		}
		switch k {
		case "":
			code, _ = val.(int64)
		case "tRsp":
			rsp, _ = val.(tarsStruct)
		}
	}
	if rsp == nil {
		return code, nil, fmt.Errorf("tars: no tRsp (code %d)", code)
	}
	return code, rsp, nil
}
