package websocket

import (
	"encoding/binary"
	"math"

	pb "github.com/yernur/astrophysics_simulation/server/proto"
)

const (
	BinaryMsgLiveTelemetry uint8 = 1

	BinaryFlagGalaxyMode uint8 = 1 << 0

	binaryHeaderSize   = 24
	binaryBodySize     = 32
	binaryQuadNodeSize = 24
)

// EncodeTelemetryFrameBinary packs a Protobuf TelemetryFrame into a compact,
// 4-byte-aligned little-endian byte slice ready for WebSocket BinaryMessage transport
func EncodeTelemetryFrameBinary(frame *pb.TelemetryFrame) []byte {
	bodies := frame.GetBodies()
	nodes := frame.GetQuadtreeNodes()

	totalSize := binaryHeaderSize + len(bodies)*binaryBodySize + len(nodes)*binaryQuadNodeSize
	buf := make([]byte, totalSize)

	var flags uint8
	if frame.GetFrameType() == "GALAXY_STATE" {
		flags |= BinaryFlagGalaxyMode
	}

	// Header (24 bytes)
	buf[0] = BinaryMsgLiveTelemetry
	buf[1] = flags
	// buf[2:4] reserved = 0
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(bodies)))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(len(nodes)))
	binary.LittleEndian.PutUint32(buf[12:16], uint32(frame.GetFrameNumber()))
	binary.LittleEndian.PutUint64(buf[16:24], math.Float64bits(frame.GetTimestamp()))

	offset := binaryHeaderSize

	// Body records (32 bytes each)
	for _, b := range bodies {
		binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(b.GetId()))
		if b.GetAlive() {
			binary.LittleEndian.PutUint32(buf[offset+4:offset+8], 1)
		}
		binary.LittleEndian.PutUint32(buf[offset+8:offset+12], math.Float32bits(float32(b.GetX())))
		binary.LittleEndian.PutUint32(buf[offset+12:offset+16], math.Float32bits(float32(b.GetY())))
		binary.LittleEndian.PutUint32(buf[offset+16:offset+20], math.Float32bits(float32(b.GetVx())))
		binary.LittleEndian.PutUint32(buf[offset+20:offset+24], math.Float32bits(float32(b.GetVy())))
		binary.LittleEndian.PutUint32(buf[offset+24:offset+28], math.Float32bits(float32(b.GetMass())))
		binary.LittleEndian.PutUint32(buf[offset+28:offset+32], math.Float32bits(float32(b.GetRadius())))
		offset += binaryBodySize
	}

	// Optional QuadTree node records (24 bytes each)
	for _, n := range nodes {
		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(float32(n.GetX())))
		binary.LittleEndian.PutUint32(buf[offset+4:offset+8], math.Float32bits(float32(n.GetY())))
		binary.LittleEndian.PutUint32(buf[offset+8:offset+12], math.Float32bits(float32(n.GetWidth())))
		binary.LittleEndian.PutUint32(buf[offset+12:offset+16], math.Float32bits(float32(n.GetHeight())))
		if n.GetIsLeaf() {
			binary.LittleEndian.PutUint32(buf[offset+16:offset+20], 1)
		}
		binary.LittleEndian.PutUint32(buf[offset+20:offset+24], uint32(n.GetDepth()))
		offset += binaryQuadNodeSize
	}

	return buf
}
