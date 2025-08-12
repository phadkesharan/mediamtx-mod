package tcp

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestParseFrameHeader(t *testing.T) {
	// Create a valid frame header
	validHeader := createValidFrameHeader()
	headerBytes := validHeader.Bytes()

	// Test parsing valid header
	t.Run("Valid header", func(t *testing.T) {
		reader := bytes.NewReader(headerBytes)
		header, err := ParseFrameHeader(reader)

		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}

		if header.MagicCode != DefaultMagicCode {
			t.Errorf("Expected magic code 0x%08x, got 0x%08x", DefaultMagicCode, header.MagicCode)
		}

		if header.MediaFrmLen != 984 { // 1024 - 40 (header size)
			t.Errorf("Expected media frame length 984, got %d", header.MediaFrmLen)
		}

		if header.CodecType != CodecTypeH264 && header.CodecType != CodecTypeH265 {
			t.Errorf("Expected codec type %d or %d, got %d", CodecTypeH264, CodecTypeH265, header.CodecType)
		}

		if header.FrmType != FrameTypeI {
			t.Errorf("Expected frame type %d, got %d", FrameTypeI, header.FrmType)
		}

		if header.TimeStampSec != 1234567890 {
			t.Errorf("Expected timestamp seconds 1234567890, got %d", header.TimeStampSec)
		}

		if header.TimeStampMsec != 500 {
			t.Errorf("Expected timestamp milliseconds 500, got %d", header.TimeStampMsec)
		}
	})

	// Test incomplete header
	t.Run("Incomplete header", func(t *testing.T) {
		reader := bytes.NewReader(headerBytes[:20]) // Only first 20 bytes
		_, err := ParseFrameHeader(reader)

		if err == nil {
			t.Fatal("Expected error for incomplete header, got nil")
		}

		if err != io.ErrUnexpectedEOF {
			t.Errorf("Expected io.ErrUnexpectedEOF, got: %v", err)
		}
	})

	// Test empty reader
	t.Run("Empty reader", func(t *testing.T) {
		reader := bytes.NewReader([]byte{})
		_, err := ParseFrameHeader(reader)

		if err == nil {
			t.Fatal("Expected error for empty reader, got nil")
		}

		if err != io.EOF {
			t.Errorf("Expected io.EOF, got: %v", err)
		}
	})
}

func TestFrameHeaderValidate(t *testing.T) {
	// Test valid header
	t.Run("Valid header", func(t *testing.T) {
		header := createValidFrameHeader()
		err := header.Validate(DefaultMagicCode)

		if err != nil {
			t.Errorf("Expected no error for valid header, got: %v", err)
		}
	})

	// Test invalid magic code
	t.Run("Invalid magic code", func(t *testing.T) {
		header := createValidFrameHeader()
		header.MagicCode = 0x87654321 // Different magic code
		err := header.Validate(DefaultMagicCode)

		if err == nil {
			t.Fatal("Expected error for invalid magic code, got nil")
		}

		if !bytes.Contains([]byte(err.Error()), []byte("invalid magic code")) {
			t.Errorf("Expected 'invalid magic code' error, got: %v", err)
		}
	})

	// Test zero media frame length
	t.Run("Zero media frame length", func(t *testing.T) {
		header := createValidFrameHeader()
		header.MediaFrmLen = 0
		err := header.Validate(DefaultMagicCode)

		if err == nil {
			t.Fatal("Expected error for zero media frame length, got nil")
		}

		if !bytes.Contains([]byte(err.Error()), []byte("invalid media frame length")) {
			t.Errorf("Expected 'invalid media frame length' error, got: %v", err)
		}
	})

	// Test excessive media frame length
	t.Run("Excessive media frame length", func(t *testing.T) {
		header := createValidFrameHeader()
		header.MediaFrmLen = 20 * 1024 * 1024 // 20MB, exceeds limit
		err := header.Validate(DefaultMagicCode)

		if err == nil {
			t.Fatal("Expected error for excessive media frame length, got nil")
		}

		if !bytes.Contains([]byte(err.Error()), []byte("invalid media frame length")) {
			t.Errorf("Expected 'invalid media frame length' error, got: %v", err)
		}
	})

	// Test unsupported codec
	t.Run("Unsupported codec", func(t *testing.T) {
		header := createValidFrameHeader()
		header.CodecType = 0xFF // Invalid codec
		err := header.Validate(DefaultMagicCode)

		if err == nil {
			t.Fatal("Expected error for unsupported codec, got nil")
		}

		if !bytes.Contains([]byte(err.Error()), []byte("unsupported codec type")) {
			t.Errorf("Expected 'unsupported codec type' error, got: %v", err)
		}
	})

	// Test with any magic code allowed
	t.Run("Any magic code allowed", func(t *testing.T) {
		header := createValidFrameHeader()
		header.MagicCode = 0x87654321 // Different magic code
		err := header.Validate(0)     // 0 means any magic code is allowed

		if err != nil {
			t.Errorf("Expected no error when any magic code is allowed, got: %v", err)
		}
	})
}

func TestFrameHeaderBytes(t *testing.T) {
	// Create a valid frame header
	original := createValidFrameHeader()

	// Convert to bytes
	headerBytes := original.Bytes()

	// Ensure correct length
	if len(headerBytes) != FrameHeaderSize {
		t.Fatalf("Expected header bytes length %d, got %d", FrameHeaderSize, len(headerBytes))
	}

	// Parse back to header
	reader := bytes.NewReader(headerBytes)
	parsed, err := ParseFrameHeader(reader)

	if err != nil {
		t.Fatalf("Failed to parse header bytes: %v", err)
	}

	// Compare fields
	if parsed.MagicCode != original.MagicCode {
		t.Errorf("Magic code mismatch: expected 0x%08x, got 0x%08x", original.MagicCode, parsed.MagicCode)
	}

	if parsed.HeaderVersion != original.HeaderVersion {
		t.Errorf("Header version mismatch: expected %d, got %d", original.HeaderVersion, parsed.HeaderVersion)
	}

	if parsed.MediaFrmLen != original.MediaFrmLen-40 { // Parsing subtracts header size
		t.Errorf("Media frame length mismatch: expected %d, got %d", original.MediaFrmLen-40, parsed.MediaFrmLen)
	}

	if parsed.CodecType != original.CodecType {
		t.Errorf("Codec type mismatch: expected %d, got %d", original.CodecType, parsed.CodecType)
	}

	if parsed.FrmType != original.FrmType {
		t.Errorf("Frame type mismatch: expected %d, got %d", original.FrmType, parsed.FrmType)
	}

	if parsed.TimeStampSec != original.TimeStampSec {
		t.Errorf("Timestamp seconds mismatch: expected %d, got %d", original.TimeStampSec, parsed.TimeStampSec)
	}

	if parsed.TimeStampMsec != original.TimeStampMsec {
		t.Errorf("Timestamp milliseconds mismatch: expected %d, got %d", original.TimeStampMsec, parsed.TimeStampMsec)
	}

	if parsed.CameraSeqNo != original.CameraSeqNo {
		t.Errorf("Camera sequence number mismatch: expected %d, got %d", original.CameraSeqNo, parsed.CameraSeqNo)
	}
}

func TestIsKeyFrame(t *testing.T) {
	// Test I-frame
	t.Run("I-frame", func(t *testing.T) {
		header := createValidFrameHeader()
		header.FrmType = FrameTypeI

		if !header.IsKeyFrame() {
			t.Error("Expected I-frame to be identified as key frame")
		}
	})

	// Test P-frame
	t.Run("P-frame", func(t *testing.T) {
		header := createValidFrameHeader()
		header.FrmType = FrameTypeP

		if header.IsKeyFrame() {
			t.Error("Expected P-frame not to be identified as key frame")
		}
	})

	// Test B-frame
	t.Run("B-frame", func(t *testing.T) {
		header := createValidFrameHeader()
		header.FrmType = FrameTypeB

		if header.IsKeyFrame() {
			t.Error("Expected B-frame not to be identified as key frame")
		}
	})
}

func TestGetCodecName(t *testing.T) {
	// Test H.264
	t.Run("H.264", func(t *testing.T) {
		header := createValidFrameHeader()
		header.CodecType = CodecTypeH264

		if header.GetCodecName() != "H264" {
			t.Errorf("Expected codec name 'H264', got '%s'", header.GetCodecName())
		}
	})

	// Test H.265
	t.Run("H.265", func(t *testing.T) {
		header := createValidFrameHeader()
		header.CodecType = CodecTypeH265

		if header.GetCodecName() != "H265" {
			t.Errorf("Expected codec name 'H265', got '%s'", header.GetCodecName())
		}
	})

	// Test unknown codec
	t.Run("Unknown codec", func(t *testing.T) {
		header := createValidFrameHeader()
		header.CodecType = 0xFF

		if header.GetCodecName() != "Unknown" {
			t.Errorf("Expected codec name 'Unknown', got '%s'", header.GetCodecName())
		}
	})
}

func TestGetTimestampMS(t *testing.T) {
	header := createValidFrameHeader()
	header.TimeStampSec = 1234
	header.TimeStampMsec = 567

	expected := uint64(1234)*1000 + uint64(567)
	if header.GetTimestampMS() != expected {
		t.Errorf("Expected timestamp %d ms, got %d ms", expected, header.GetTimestampMS())
	}
}

// Helper function to create a valid frame header for testing
func createValidFrameHeader() *FrameHeader {
	return &FrameHeader{
		MagicCode:          DefaultMagicCode,
		HeaderVersion:      1,
		ProductType:        2,
		MediaFrmLen:        1024,
		TimeStampSec:       1234567890,
		TimeStampMsec:      500,
		StreamType:         StreamTypeVideo, // Video stream
		CodecType:          CodecTypeH264,   // H.264 video codec
		FPS:                30,
		FrmType:            FrameTypeI,
		VidResolution:      5,
		VidFormat:          1,
		ScanType:           1,
		PlayBackStatus:     0,
		VidLoss:            0,
		AudSampleFrq:       48000,
		PlaybackSynNum:     0,
		ReserveByte:        [5]uint8{0, 0, 0, 0, 0},
		PreReserveMediaLen: 1024,
		CameraSeqNo:        1,
	}
}

// Test for handling malformed data
func TestMalformedData(t *testing.T) {
	// Create a buffer with random data
	randomData := make([]byte, FrameHeaderSize)
	for i := range randomData {
		randomData[i] = byte(i % 256)
	}

	// Ensure the magic code is invalid
	binary.LittleEndian.PutUint32(randomData[0:4], 0xDEADBEEF)

	// Parse the random data
	reader := bytes.NewReader(randomData)
	header, err := ParseFrameHeader(reader)

	// Parsing should succeed but validation should fail
	if err != nil {
		t.Fatalf("Expected parsing to succeed with malformed data, got error: %v", err)
	}

	// Validate should fail due to invalid magic code
	err = header.Validate(DefaultMagicCode)
	if err == nil {
		t.Fatal("Expected validation to fail with malformed data, got nil error")
	}

	if !bytes.Contains([]byte(err.Error()), []byte("invalid magic code")) {
		t.Errorf("Expected 'invalid magic code' error, got: %v", err)
	}
}
