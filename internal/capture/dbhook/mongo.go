package dbhook

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/zzqDeco/shadiff/internal/dbtype"
	"github.com/zzqDeco/shadiff/internal/model"
)

// MongoHook is a MongoDB protocol proxy that parses the OP_MSG Wire Protocol.
type MongoHook struct {
	*tcpProxy
}

// MongoDB Wire Protocol constants.
const (
	opMsgOpCode        = 2013 // OP_MSG
	opMsgFlagChecksum  = 1 << 0
	maxMongoMessageLen = 16 * 1024 * 1024
	bsonTimeFormatUTC  = "2006-01-02T15:04:05.000Z"
)

type mongoParser struct {
	buf []byte
}

func NewMongoHook(listenAddr, targetAddr string) *MongoHook {
	return &MongoHook{
		tcpProxy: newTCPProxy(dbtype.Mongo, listenAddr, targetAddr, func() protocolParser {
			return &mongoParser{}
		}),
	}
}

func (p *mongoParser) Feed(data []byte) []model.SideEffect {
	p.buf = append(p.buf, data...)

	var effects []model.SideEffect
	for len(p.buf) >= 16 {
		msgLen := int(binary.LittleEndian.Uint32(p.buf[0:4]))
		if msgLen < 16 || msgLen > maxMongoMessageLen {
			p.buf = nil
			return effects
		}
		if len(p.buf) < msgLen {
			break
		}

		opCode := int(binary.LittleEndian.Uint32(p.buf[12:16]))
		if opCode == opMsgOpCode {
			effects = append(effects, parseOpMsg(p.buf[16:msgLen])...)
		}
		p.buf = p.buf[msgLen:]
	}

	if len(p.buf) > maxMongoMessageLen {
		p.buf = nil
	}
	return effects
}

// parseOpMsg parses a MongoDB OP_MSG body including Section Kind 0 (body document),
// Section Kind 1 (document sequence), and optional CRC32C checksums.
func parseOpMsg(body []byte) []model.SideEffect {
	if len(body) < 5 {
		return nil
	}

	flagBits := binary.LittleEndian.Uint32(body[0:4])
	end := len(body)
	if flagBits&opMsgFlagChecksum != 0 {
		if len(body) < 9 {
			return nil
		}
		end -= 4
	}

	var (
		bodyDocs  []map[string]any
		sequences = make(map[string][]any)
	)
	offset := 4 // flagBits
	for offset < end {
		kind := body[offset]
		offset++

		switch kind {
		case 0: // Body section (single BSON document)
			if offset+4 > end {
				offset = end
				break
			}
			docLen := int(binary.LittleEndian.Uint32(body[offset : offset+4]))
			if docLen < 5 || offset+docLen > end {
				offset = end
				break
			}
			if doc := simpleBSONToMap(body[offset : offset+docLen]); doc != nil {
				bodyDocs = append(bodyDocs, doc)
			}
			offset += docLen
		case 1: // Document Sequence section
			if offset+4 > end {
				offset = end
				break
			}
			secStart := offset
			secLen := int(binary.LittleEndian.Uint32(body[secStart : secStart+4]))
			if secLen < 4 || secStart+secLen > end {
				offset = end
				break
			}
			secEnd := secStart + secLen
			seqPos := secStart + 4

			idEnd := seqPos
			for idEnd < secEnd && body[idEnd] != 0 {
				idEnd++
			}
			if idEnd < secEnd {
				identifier := string(body[seqPos:idEnd])
				seqPos = idEnd + 1
				for seqPos+4 <= secEnd {
					docLen := int(binary.LittleEndian.Uint32(body[seqPos : seqPos+4]))
					if docLen < 5 || seqPos+docLen > secEnd {
						break
					}
					if subDoc := simpleBSONToMap(body[seqPos : seqPos+docLen]); subDoc != nil {
						sequences[identifier] = append(sequences[identifier], subDoc)
					}
					seqPos += docLen
				}
			}
			offset = secEnd
		default:
			offset = end
		}
	}

	var effects []model.SideEffect
	for _, doc := range bodyDocs {
		for identifier, seqDocs := range sequences {
			if existing, ok := doc[identifier]; ok {
				if existingSlice, ok := existing.([]any); ok {
					doc[identifier] = append(existingSlice, seqDocs...)
					continue
				}
			}
			doc[identifier] = seqDocs
		}
		if effect, ok := extractMongoCommandFromDoc(doc); ok {
			effects = append(effects, effect)
		}
	}

	return effects
}

// extractMongoCommand extracts MongoDB command information from a single BSON document.
func extractMongoCommand(bsonDoc []byte) (model.SideEffect, bool) {
	doc := simpleBSONToMap(bsonDoc)
	return extractMongoCommandFromDoc(doc)
}

func extractMongoCommandFromDoc(doc map[string]any) (model.SideEffect, bool) {
	if doc == nil {
		return model.SideEffect{}, false
	}

	payload := model.MongoSideEffect{}
	if db, ok := doc["$db"]; ok {
		if dbStr, ok := db.(string); ok {
			payload.Database = dbStr
		}
	}

	mongoCommands := []string{
		"find", "insert", "update", "delete", "aggregate", "count",
		"distinct", "findAndModify", "countDocuments", "createIndexes", "deleteIndexes", "drop",
	}
	for _, cmd := range mongoCommands {
		if coll, ok := doc[cmd]; ok {
			payload.Operation = cmd
			if collStr, ok := coll.(string); ok {
				payload.Collection = collStr
			}
			break
		}
	}
	if payload.Operation == "" {
		return model.SideEffect{}, false
	}

	switch {
	case doc["filter"] != nil:
		payload.Filter = doc["filter"]
	case doc["query"] != nil:
		payload.Filter = doc["query"]
	case doc["deletes"] != nil:
		payload.Filter = doc["deletes"]
	case doc["pipeline"] != nil:
		payload.Filter = doc["pipeline"]
	}

	switch {
	case doc["updates"] != nil:
		payload.Update = doc["updates"]
	case doc["update"] != nil:
		payload.Update = doc["update"]
	}

	if docs, ok := doc["documents"]; ok && docs != nil {
		payload.Documents = docs
		if slice, ok := docs.([]any); ok {
			payload.DocCount = int64(len(slice))
		}
	}

	return model.NewMongoSideEffect(payload, time.Now().UnixMilli()), true
}

// simpleBSONToMap is a lightweight BSON parser that extracts JSON-friendly Go values.
func simpleBSONToMap(data []byte) map[string]any {
	result := make(map[string]any)
	if !parseBSONElements(data, func(key string, val any) {
		result[key] = val
	}) {
		return nil
	}
	return result
}

// simpleBSONToArray parses a BSON array document (0x04) into an ordered Go slice.
func simpleBSONToArray(data []byte) []any {
	result := make([]any, 0)
	if !parseBSONElements(data, func(_ string, val any) {
		result = append(result, val)
	}) {
		return nil
	}
	return result
}

func parseBSONElements(data []byte, onElem func(key string, val any)) bool {
	if len(data) < 5 {
		return false
	}

	docLen := int(binary.LittleEndian.Uint32(data[0:4]))
	if docLen < 5 || docLen > len(data) {
		return false
	}

	limit := docLen - 1 // final byte is the 0x00 document terminator
	offset := 4
	for offset < limit {
		elemType := data[offset]
		offset++

		keyEnd := offset
		for keyEnd < limit && data[keyEnd] != 0 {
			keyEnd++
		}
		if keyEnd >= limit {
			break
		}
		key := string(data[offset:keyEnd])
		offset = keyEnd + 1

		switch elemType {
		case 0x01: // 64-bit IEEE 754 floating point (double)
			if offset+8 > limit {
				return true
			}
			onElem(key, math.Float64frombits(binary.LittleEndian.Uint64(data[offset:offset+8])))
			offset += 8
		case 0x02, 0x0D, 0x0E: // UTF-8 string, JavaScript code, Symbol
			if offset+4 > limit {
				return true
			}
			strLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
			offset += 4
			if strLen < 1 || offset+strLen > limit {
				return true
			}
			onElem(key, string(data[offset:offset+strLen-1]))
			offset += strLen
		case 0x03: // Embedded document
			if offset+4 > limit {
				return true
			}
			subDocLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
			if subDocLen < 5 || offset+subDocLen > limit {
				return true
			}
			if subMap := simpleBSONToMap(data[offset : offset+subDocLen]); subMap != nil {
				onElem(key, subMap)
			}
			offset += subDocLen
		case 0x04: // Array
			if offset+4 > limit {
				return true
			}
			subDocLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
			if subDocLen < 5 || offset+subDocLen > limit {
				return true
			}
			if subArr := simpleBSONToArray(data[offset : offset+subDocLen]); subArr != nil {
				onElem(key, subArr)
			}
			offset += subDocLen
		case 0x05: // Binary data: len(4) + subtype(1) + bytes(len)
			if offset+5 > limit {
				return true
			}
			binLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
			subtype := data[offset+4]
			offset += 5
			if binLen < 0 || offset+binLen > limit {
				return true
			}
			encoded := base64.StdEncoding.EncodeToString(data[offset : offset+binLen])
			onElem(key, fmt.Sprintf("binary(%d):%s", subtype, encoded))
			offset += binLen
		case 0x06, 0x0A: // Undefined (deprecated), Null
			onElem(key, nil)
		case 0x07: // ObjectId (12 bytes)
			if offset+12 > limit {
				return true
			}
			onElem(key, "ObjectId("+hex.EncodeToString(data[offset:offset+12])+")")
			offset += 12
		case 0x08: // Boolean
			if offset >= limit {
				return true
			}
			onElem(key, data[offset] != 0)
			offset++
		case 0x09: // UTC datetime (int64 ms since epoch)
			if offset+8 > limit {
				return true
			}
			ms := int64(binary.LittleEndian.Uint64(data[offset : offset+8]))
			onElem(key, time.UnixMilli(ms).UTC().Format(bsonTimeFormatUTC))
			offset += 8
		case 0x0B: // Regular expression: cstring pattern + cstring options
			patEnd := offset
			for patEnd < limit && data[patEnd] != 0 {
				patEnd++
			}
			if patEnd >= limit {
				return true
			}
			pattern := string(data[offset:patEnd])
			offset = patEnd + 1

			optEnd := offset
			for optEnd < limit && data[optEnd] != 0 {
				optEnd++
			}
			if optEnd >= limit {
				return true
			}
			options := string(data[offset:optEnd])
			offset = optEnd + 1
			onElem(key, "/"+pattern+"/"+options)
		case 0x0F: // JavaScript code with scope: total length(4) + code + scope doc
			if offset+4 > limit {
				return true
			}
			totalLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
			if totalLen < 4 || offset+totalLen > limit {
				return true
			}
			onElem(key, "<code_w_scope>")
			offset += totalLen
		case 0x10: // 32-bit signed integer
			if offset+4 > limit {
				return true
			}
			onElem(key, int(int32(binary.LittleEndian.Uint32(data[offset:offset+4]))))
			offset += 4
		case 0x11: // Timestamp (uint64)
			if offset+8 > limit {
				return true
			}
			onElem(key, binary.LittleEndian.Uint64(data[offset:offset+8]))
			offset += 8
		case 0x12: // 64-bit signed integer
			if offset+8 > limit {
				return true
			}
			onElem(key, int64(binary.LittleEndian.Uint64(data[offset:offset+8])))
			offset += 8
		case 0x13: // 128-bit decimal floating point (Decimal128)
			if offset+16 > limit {
				return true
			}
			onElem(key, "Decimal128("+hex.EncodeToString(data[offset:offset+16])+")")
			offset += 16
		case 0xFF: // MinKey (0 payload bytes)
			onElem(key, "$minKey")
		case 0x7F: // MaxKey (0 payload bytes)
			onElem(key, "$maxKey")
		default:
			return true
		}
	}

	return true
}

// MongoCommandToJSON converts a MongoDB command to readable JSON for logging and reporting.
func MongoCommandToJSON(effect model.SideEffect) string {
	payload := effect.Mongo()
	if payload == nil {
		payload = &model.MongoSideEffect{}
	}
	cmd := map[string]any{
		"operation":  payload.Operation,
		"collection": payload.Collection,
		"database":   payload.Database,
	}
	if payload.Filter != nil {
		cmd["filter"] = payload.Filter
	}
	if payload.Update != nil {
		cmd["update"] = payload.Update
	}
	if payload.Documents != nil {
		cmd["documents"] = payload.Documents
	}
	data, _ := json.Marshal(cmd)
	return string(data)
}
