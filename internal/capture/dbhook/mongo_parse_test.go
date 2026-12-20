package dbhook

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/zzqDeco/shadiff/internal/model"
)

// buildBSONString creates a BSON UTF-8 string element: type(1) + key(cstring) + strlen(4) + value + null
func buildBSONString(key, value string) []byte {
	var b []byte
	b = append(b, 0x02) // type: string
	b = append(b, []byte(key)...)
	b = append(b, 0x00) // null terminator for key
	strBytes := append([]byte(value), 0x00)
	lenBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(lenBuf, uint32(len(strBytes)))
	b = append(b, lenBuf...)
	b = append(b, strBytes...)
	return b
}

// buildBSONInt32 creates a BSON int32 element: type(1) + key(cstring) + int32(4)
func buildBSONInt32(key string, val int32) []byte {
	var b []byte
	b = append(b, 0x10) // type: int32
	b = append(b, []byte(key)...)
	b = append(b, 0x00) // null terminator for key
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, uint32(val))
	b = append(b, buf...)
	return b
}

// buildBSONDoc wraps elements into a BSON document: length(4) + elements + null terminator(1)
func buildBSONDoc(elements ...[]byte) []byte {
	var body []byte
	for _, elem := range elements {
		body = append(body, elem...)
	}
	body = append(body, 0x00) // document null terminator
	docLen := 4 + len(body)
	lenBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(lenBuf, uint32(docLen))
	return append(lenBuf, body...)
}

func TestSimpleBSONToMap_ValidStringDocument(t *testing.T) {
	doc := buildBSONDoc(
		buildBSONString("find", "users"),
		buildBSONString("$db", "mydb"),
	)

	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map")
	}

	if v, ok := result["find"]; !ok {
		t.Fatal("expected key 'find'")
	} else if v != "users" {
		t.Fatalf("expected 'users', got %v", v)
	}

	if v, ok := result["$db"]; !ok {
		t.Fatal("expected key '$db'")
	} else if v != "mydb" {
		t.Fatalf("expected 'mydb', got %v", v)
	}
}

func TestSimpleBSONToMap_Int32(t *testing.T) {
	doc := buildBSONDoc(
		buildBSONString("count", "orders"),
		buildBSONInt32("limit", 42),
	)

	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map")
	}

	if v, ok := result["limit"]; !ok {
		t.Fatal("expected key 'limit'")
	} else if v != int(42) {
		t.Fatalf("expected 42, got %v (type %T)", v, v)
	}
}

func TestSimpleBSONToMap_Nil(t *testing.T) {
	result := simpleBSONToMap(nil)
	if result != nil {
		t.Fatalf("expected nil for nil input, got %v", result)
	}
}

func TestSimpleBSONToMap_Empty(t *testing.T) {
	result := simpleBSONToMap([]byte{})
	if result != nil {
		t.Fatalf("expected nil for empty input, got %v", result)
	}
}

func TestSimpleBSONToMap_TooShort(t *testing.T) {
	result := simpleBSONToMap([]byte{0x01, 0x02, 0x03})
	if result != nil {
		t.Fatalf("expected nil for short input, got %v", result)
	}
}

func TestSimpleBSONToMap_InvalidLength(t *testing.T) {
	// Document claims length 100 but actual data is only 5 bytes
	data := make([]byte, 5)
	binary.LittleEndian.PutUint32(data[0:4], 100)
	data[4] = 0x00

	result := simpleBSONToMap(data)
	if result != nil {
		t.Fatalf("expected nil for invalid length, got %v", result)
	}
}

func TestSimpleBSONToMap_EmptyDocument(t *testing.T) {
	// Minimal valid BSON: length 5 = 4 (length) + 1 (null terminator)
	doc := buildBSONDoc()
	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map for empty document")
	}
	if len(result) != 0 {
		t.Fatalf("expected empty map, got %v", result)
	}
}

func TestSimpleBSONToMap_Boolean(t *testing.T) {
	// Build boolean element manually: type(0x08) + key + null + value(1 byte)
	var elem []byte
	elem = append(elem, 0x08) // type: boolean
	elem = append(elem, []byte("active")...)
	elem = append(elem, 0x00) // null terminator for key
	elem = append(elem, 0x01) // true

	doc := buildBSONDoc(elem)
	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map")
	}
	if v, ok := result["active"]; !ok {
		t.Fatal("expected key 'active'")
	} else if v != true {
		t.Fatalf("expected true, got %v", v)
	}
}

func TestSimpleBSONToMap_Null(t *testing.T) {
	// Build null element: type(0x0A) + key + null terminator
	var elem []byte
	elem = append(elem, 0x0A) // type: null
	elem = append(elem, []byte("empty")...)
	elem = append(elem, 0x00)

	doc := buildBSONDoc(elem)
	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map")
	}
	if _, ok := result["empty"]; !ok {
		t.Fatal("expected key 'empty'")
	}
	if result["empty"] != nil {
		t.Fatalf("expected nil value, got %v", result["empty"])
	}
}

func TestSimpleBSONToMap_SubDocument(t *testing.T) {
	// Build a sub-document element (type 0x03)
	subDoc := buildBSONDoc(
		buildBSONString("name", "test"),
	)

	var elem []byte
	elem = append(elem, 0x03) // type: document
	elem = append(elem, []byte("filter")...)
	elem = append(elem, 0x00)
	elem = append(elem, subDoc...)

	doc := buildBSONDoc(elem)
	result := simpleBSONToMap(doc)
	if result == nil {
		t.Fatal("expected non-nil map")
	}

	sub, ok := result["filter"]
	if !ok {
		t.Fatal("expected key 'filter'")
	}
	subMap, ok := sub.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T", sub)
	}
	if subMap["name"] != "test" {
		t.Fatalf("expected sub-document name='test', got %v", subMap["name"])
	}
}

func TestMongoCommandToJSON_BasicCommand(t *testing.T) {
	effect := model.NewMongoSideEffect(model.MongoSideEffect{
		Operation:  "find",
		Collection: "users",
		Database:   "testdb",
	}, 1700000000000)

	result := MongoCommandToJSON(effect)
	if result == "" {
		t.Fatal("expected non-empty JSON string")
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		t.Fatalf("expected valid JSON, got error: %v", err)
	}

	if parsed["operation"] != "find" {
		t.Fatalf("expected operation 'find', got %v", parsed["operation"])
	}
	if parsed["collection"] != "users" {
		t.Fatalf("expected collection 'users', got %v", parsed["collection"])
	}
	if parsed["database"] != "testdb" {
		t.Fatalf("expected database 'testdb', got %v", parsed["database"])
	}
}

func TestMongoCommandToJSON_WithFilter(t *testing.T) {
	effect := model.NewMongoSideEffect(model.MongoSideEffect{
		Operation:  "find",
		Collection: "users",
		Database:   "testdb",
		Filter:     map[string]any{"age": 25},
	}, 1700000000000)

	result := MongoCommandToJSON(effect)

	var parsed map[string]any
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		t.Fatalf("expected valid JSON, got error: %v", err)
	}

	if parsed["filter"] == nil {
		t.Fatal("expected filter in JSON output")
	}
}

func TestMongoCommandToJSON_WithNilOptionalFields(t *testing.T) {
	effect := model.NewMongoSideEffect(model.MongoSideEffect{
		Operation:  "insert",
		Collection: "logs",
		Database:   "app",
	}, 1700000000000)

	result := MongoCommandToJSON(effect)

	var parsed map[string]any
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		t.Fatalf("expected valid JSON, got error: %v", err)
	}

	// filter, update, documents should be absent when nil
	if _, ok := parsed["filter"]; ok {
		t.Fatal("expected no 'filter' key when Filter is nil")
	}
	if _, ok := parsed["update"]; ok {
		t.Fatal("expected no 'update' key when Update is nil")
	}
	if _, ok := parsed["documents"]; ok {
		t.Fatal("expected no 'documents' key when Documents is nil")
	}
}

func TestSimpleBSONToMap_ExtendedTypesAndNegativeInt32PreservesTrailingDB(t *testing.T) {
	// Double (0x01)
	doubleElem := append([]byte{0x01}, []byte("price\x00")...)
	doubleBuf := make([]byte, 8)
	binary.LittleEndian.PutUint64(doubleBuf, math.Float64bits(19.95))
	doubleElem = append(doubleElem, doubleBuf...)

	// ObjectId (0x07)
	oidBytes := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c}
	oidElem := append([]byte{0x07}, []byte("_id\x00")...)
	oidElem = append(oidElem, oidBytes...)

	// UTC datetime (0x09)
	dt := time.Date(2025, 6, 1, 12, 30, 0, 0, time.UTC)
	dtElem := append([]byte{0x09}, []byte("createdAt\x00")...)
	dtBuf := make([]byte, 8)
	binary.LittleEndian.PutUint64(dtBuf, uint64(dt.UnixMilli()))
	dtElem = append(dtElem, dtBuf...)

	// Binary (0x05)
	binElem := append([]byte{0x05}, []byte("raw\x00")...)
	binLenBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(binLenBuf, 3)
	binElem = append(binElem, binLenBuf...)
	binElem = append(binElem, 0x00, 'a', 'b', 'c')

	// Regex (0x0B)
	regexElem := append([]byte{0x0B}, []byte("pattern\x00")...)
	regexElem = append(regexElem, []byte("^ada\x00i\x00")...)

	// Array (0x04)
	arrDoc := buildBSONDoc(buildBSONString("0", "alpha"), buildBSONString("1", "beta"))
	arrElem := append([]byte{0x04}, []byte("tags\x00")...)
	arrElem = append(arrElem, arrDoc...)

	// Decimal128 (0x13)
	decElem := append([]byte{0x13}, []byte("amount\x00")...)
	decElem = append(decElem, make([]byte, 16)...)

	// MinKey (0xFF) & MaxKey (0x7F)
	minElem := append([]byte{0xFF}, []byte("min\x00")...)
	maxElem := append([]byte{0x7F}, []byte("max\x00")...)

	doc := buildBSONDoc(
		buildBSONInt32("sortDir", -1),
		doubleElem,
		oidElem,
		dtElem,
		binElem,
		regexElem,
		arrElem,
		decElem,
		minElem,
		maxElem,
		buildBSONString("$db", "prod"),
	)

	got := simpleBSONToMap(doc)
	if got == nil {
		t.Fatal("expected non-nil map")
	}
	if got["sortDir"] != -1 {
		t.Fatalf("sortDir = %v (%T), want -1", got["sortDir"], got["sortDir"])
	}
	if got["price"] != 19.95 {
		t.Fatalf("price = %v, want 19.95", got["price"])
	}
	if got["_id"] != "ObjectId(0102030405060708090a0b0c)" {
		t.Fatalf("_id = %v", got["_id"])
	}
	if got["createdAt"] != "2025-06-01T12:30:00.000Z" {
		t.Fatalf("createdAt = %v", got["createdAt"])
	}
	if got["raw"] != "binary(0):YWJj" {
		t.Fatalf("raw = %v", got["raw"])
	}
	if got["pattern"] != "/^ada/i" {
		t.Fatalf("pattern = %v", got["pattern"])
	}
	if !reflect.DeepEqual(got["tags"], []any{"alpha", "beta"}) {
		t.Fatalf("tags = %#v, want [alpha beta]", got["tags"])
	}
	if got["$db"] != "prod" {
		t.Fatalf("$db = %v, want prod (must not truncate after extended BSON types)", got["$db"])
	}
}

func TestParseOpMsg_DocumentSequenceAndChecksumFlag(t *testing.T) {
	// Section Kind 0: {"insert": "users", "$db": "app"}
	cmdDoc := buildBSONDoc(
		buildBSONString("insert", "users"),
		buildBSONString("$db", "app"),
	)
	// Section Kind 1: identifier "documents\x00" + two inserted BSON documents
	doc1 := buildBSONDoc(buildBSONString("name", "ada"))
	doc2 := buildBSONDoc(buildBSONString("name", "grace"))
	seqPayload := append([]byte("documents\x00"), doc1...)
	seqPayload = append(seqPayload, doc2...)
	seqLenBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(seqLenBuf, uint32(4+len(seqPayload)))

	body := make([]byte, 4)
	binary.LittleEndian.PutUint32(body[0:4], opMsgFlagChecksum) // bit 0 checksumPresent
	body = append(body, 0)                                      // kind 0
	body = append(body, cmdDoc...)
	body = append(body, 1) // kind 1
	body = append(body, seqLenBuf...)
	body = append(body, seqPayload...)
	body = append(body, 0xde, 0xad, 0xbe, 0xef) // trailing 4-byte CRC32C checksum

	effects := parseOpMsg(body)
	if len(effects) != 1 {
		t.Fatalf("effect count = %d, want 1: %+v", len(effects), effects)
	}
	m := effects[0].Mongo()
	if m.Operation != "insert" || m.Collection != "users" || m.Database != "app" {
		t.Fatalf("unexpected mongo payload: %+v", m)
	}
	if m.DocCount != 2 {
		t.Fatalf("DocCount = %d, want 2", m.DocCount)
	}
	docs, ok := m.Documents.([]any)
	if !ok || len(docs) != 2 {
		t.Fatalf("Documents = %#v, want 2-element slice", m.Documents)
	}
}
