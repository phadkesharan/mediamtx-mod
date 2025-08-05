package streaming

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

type NALUnitH265 struct {
	Type    uint8
	Data    []byte
	IsIDR   bool
	IsVPS   bool // Video Parameter Set (H.265 specific)
	IsSPS   bool // Sequence Parameter Set
	IsPPS   bool // Picture Parameter Set
	IsSlice bool
	IsCRA   bool // Clean Random Access (H.265 specific)
	IsBLA   bool // Broken Link Access (H.265 specific)
	IsTrail bool // Trailing pictures
	IsAUD   bool // Access Unit Delimiter
}

func ParseNALUnitsH265(file *os.File) ([]NALUnitH265, error) {
	var nalUnits []NALUnitH265
	var buffer bytes.Buffer

	// Read file in chunks
	chunk := make([]byte, 4096)
	for {
		n, err := file.Read(chunk)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		buffer.Write(chunk[:n])
	}

	data := buffer.Bytes()

	// Find NAL units by looking for start codes
	for i := 0; i < len(data)-4; {
		// Look for 4-byte start code
		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x00 && data[i+3] == 0x01 {
			start := i
			nextStart := findNextStartCodeH265(data, i+4)

			if nextStart == -1 {
				nextStart = len(data)
			}

			nalData := data[start:nextStart]
			nalUnit := parseNALUnitH265(nalData)
			nalUnits = append(nalUnits, nalUnit)

			i = nextStart
		} else if i < len(data)-3 && data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 {
			start := i
			nextStart := findNextStartCodeH265(data, i+3)

			if nextStart == -1 {
				nextStart = len(data)
			}

			nalData := data[start:nextStart]
			nalUnit := parseNALUnitH265(nalData)
			nalUnits = append(nalUnits, nalUnit)

			i = nextStart
		} else {
			i++
		}
	}

	return nalUnits, nil
}

func findNextStartCodeH265(data []byte, start int) int {
	for i := start; i < len(data)-3; i++ {
		if data[i] == 0x00 && data[i+1] == 0x00 {
			if i+3 < len(data) && data[i+2] == 0x00 && data[i+3] == 0x01 {
				return i // 4-byte start code
			}
			if i+2 < len(data) && data[i+2] == 0x01 {
				return i // 3-byte start code
			}
		}
	}
	return -1
}

func parseNALUnitH265(data []byte) NALUnitH265 {
	nal := NALUnitH265{Data: data}

	// Find the NAL header (skip start code)
	headerPos := 4
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x01 {
		headerPos = 4
	} else if len(data) >= 3 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 {
		headerPos = 3
	}

	if headerPos+1 < len(data) {
		// H.265 NAL unit header is 2 bytes
		nalHeader := binary.BigEndian.Uint16(data[headerPos : headerPos+2])
		nal.Type = uint8((nalHeader >> 9) & 0x3F) // Extract NAL unit type from bits 15-9

		// H.265 NAL unit types (RFC 7798)
		switch nal.Type {
		case 0, 1: // TRAIL_N, TRAIL_R - Trailing pictures (P-frames typically)
			nal.IsSlice = true
			nal.IsTrail = true
		case 2, 3: // TSA_N, TSA_R - Temporal sub-layer access
			nal.IsSlice = true
		case 4, 5: // STSA_N, STSA_R - Step-wise temporal sub-layer access
			nal.IsSlice = true
		case 6, 7: // RADL_N, RADL_R - Random access decodable leading
			nal.IsSlice = true
		case 8, 9: // RASL_N, RASL_R - Random access skipped leading
			nal.IsSlice = true
		case 16, 17, 18: // BLA_W_LP, BLA_W_RADL, BLA_N_LP - Broken link access (I-frames)
			nal.IsSlice = true
			nal.IsBLA = true
		case 19, 20: // IDR_W_RADL, IDR_N_LP - Instantaneous decoder refresh (I-frames)
			nal.IsSlice = true
			nal.IsIDR = true
		case 21: // CRA_NUT - Clean random access (I-frames)
			nal.IsSlice = true
			nal.IsCRA = true
		case 32: // VPS_NUT - Video parameter set
			nal.IsVPS = true
		case 33: // SPS_NUT - Sequence parameter set
			nal.IsSPS = true
		case 34: // PPS_NUT - Picture parameter set
			nal.IsPPS = true
		case 35: // AUD_NUT - Access unit delimiter
			nal.IsAUD = true
		case 36: // EOS_NUT - End of sequence
			// End of sequence
		case 37: // EOB_NUT - End of bitstream
			// End of bitstream
		case 38: // FD_NUT - Filler data
			// Filler data
		case 39, 40: // PREFIX_SEI_NUT, SUFFIX_SEI_NUT - SEI
			// Supplemental enhancement information
		}
	}

	return nal
}

// Improved frame grouping logic
func GroupNALUnitsIntoFramesH265(nalUnits []NALUnitH265) [][]NALUnitH265 {
	var frames [][]NALUnitH265
	var currentFrame []NALUnitH265

	for _, nal := range nalUnits {
		// Check if this NAL unit starts a new frame
		isNewFrame := false

		if nal.IsAUD {
			// Access Unit Delimiter always starts a new frame
			isNewFrame = true
		} else if nal.IsSlice {
			// Check if this is the first slice of a new frame
			if len(currentFrame) == 0 {
				// First NAL unit, start new frame
				isNewFrame = false // Don't create new frame yet, add to current
			} else {
				// Check if previous frame has slices - if so, this starts a new frame
				if hasSliceInFrame(currentFrame) {
					isNewFrame = true
				}
			}
		} else if (nal.IsVPS || nal.IsSPS || nal.IsPPS) && len(currentFrame) > 0 && hasSliceInFrame(currentFrame) {
			// Parameter sets after a complete frame start a new frame
			isNewFrame = true
		}

		// If starting a new frame, save the current one
		if isNewFrame && len(currentFrame) > 0 {
			frames = append(frames, currentFrame)
			currentFrame = []NALUnitH265{}
		}

		// Add current NAL to frame
		currentFrame = append(currentFrame, nal)

		// For debugging: print frame boundaries
		// if isNewFrame {
		// 	fmt.Printf("New frame started at NAL %d (type %d)\n", i, nal.Type)
		// }
	}

	// Add the last frame if it exists
	if len(currentFrame) > 0 {
		frames = append(frames, currentFrame)
	}

	return frames
}

func hasSliceInFrame(frame []NALUnitH265) bool {
	for _, nal := range frame {
		if nal.IsSlice {
			return true
		}
	}
	return false
}

// Improved frame type determination
func DetermineFrameTypeH265(frame []NALUnitH265) uint8 {
	// Check for I-frames first (IDR, CRA, BLA)
	for _, nal := range frame {
		if nal.IsIDR || nal.IsCRA || nal.IsBLA {
			return 0 // I-frame
		}
	}

	// Check for P-frames (trailing pictures and other slice types)
	for _, nal := range frame {
		if nal.IsSlice {
			return 1 // P-frame
		}
	}

	return 2 // Other frame type
}

// Additional helper function to analyze frame composition
func AnalyzeFrame(frame []NALUnitH265) {
	fmt.Printf("Frame contains %d NAL units:\n", len(frame))
	for i, nal := range frame {
		fmt.Printf("  NAL %d: Type %d, IsSlice: %v, IsIDR: %v, IsCRA: %v, IsBLA: %v\n",
			i, nal.Type, nal.IsSlice, nal.IsIDR, nal.IsCRA, nal.IsBLA)
	}
	frameType := DetermineFrameTypeH265(frame)
	typeStr := "Other"
	if frameType == 0 {
		typeStr = "I-frame"
	} else if frameType == 1 {
		typeStr = "P-frame"
	}
	fmt.Printf("Frame type: %s\n\n", typeStr)
}
