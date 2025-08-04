package main

import (
	"bytes"
	"encoding/binary"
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
}

// // H.265 NAL parsing
// func ParseNALUnitsH265(file *os.File) ([]NALUnitH265, error) {
// 	var nalUnits []NALUnitH265
// 	var buffer bytes.Buffer
// 	chunk := make([]byte, 4096)
// 	for {
// 		n, err := file.Read(chunk)
// 		if err != nil {
// 			if err == io.EOF {
// 				break
// 			}
// 			return nil, err
// 		}
// 		buffer.Write(chunk[:n])
// 	}
// 	data := buffer.Bytes()
// 	for i := 0; i < len(data)-4; {
// 		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x00 && data[i+3] == 0x01 {
// 			start := i
// 			nextStart := findNextStartCode(data, i+4)
// 			if nextStart == -1 {
// 				nextStart = len(data)
// 			}
// 			nalData := data[start:nextStart]
// 			nalUnit := parseNALUnitH265(nalData)
// 			nalUnits = append(nalUnits, nalUnit)
// 			i = nextStart
// 		} else if i < len(data)-3 && data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 {
// 			start := i
// 			nextStart := findNextStartCode(data, i+3)
// 			if nextStart == -1 {
// 				nextStart = len(data)
// 			}
// 			nalData := data[start:nextStart]
// 			nalUnit := parseNALUnitH265(nalData)
// 			nalUnits = append(nalUnits, nalUnit)
// 			i = nextStart
// 		} else {
// 			i++
// 		}
// 	}
// 	return nalUnits, nil
// }

// func parseNALUnitH265(data []byte) NALUnitH265 {
// 	nal := NALUnitH265{Data: data}
// 	headerPos := 4
// 	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x01 {
// 		headerPos = 4
// 	} else if len(data) >= 3 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 {
// 		headerPos = 3
// 	}
// 	if headerPos+1 < len(data) {
// 		nalHeader := binary.BigEndian.Uint16(data[headerPos : headerPos+2])
// 		nal.Type = uint8((nalHeader >> 9) & 0x3F)
// 		// Only set IsSlice for types 0-21
// 		if nal.Type <= 21 {
// 			nal.IsSlice = true
// 		}
// 		if nal.Type == 19 || nal.Type == 20 {
// 			nal.IsIDR = true
// 		}
// 		if nal.Type == 33 {
// 			nal.IsSPS = true
// 		}
// 		if nal.Type == 34 {
// 			nal.IsPPS = true
// 		}
// 	}
// 	return nal
// }

// func GroupNALUnitsIntoFramesH265(nalUnits []NALUnitH265) [][]NALUnitH265 {
// 	var frames [][]NALUnitH265
// 	var currentFrame []NALUnitH265
// 	for _, nal := range nalUnits {
// 		if nal.IsSPS || nal.IsPPS {
// 			if len(currentFrame) > 0 {
// 				frames = append(frames, currentFrame)
// 				currentFrame = []NALUnitH265{}
// 			}
// 			currentFrame = append(currentFrame, nal)
// 		} else if nal.IsSlice || nal.IsIDR {
// 			currentFrame = append(currentFrame, nal)
// 			if len(currentFrame) > 0 {
// 				frames = append(frames, currentFrame)
// 				currentFrame = []NALUnitH265{}
// 			}
// 		} else {
// 			currentFrame = append(currentFrame, nal)
// 		}
// 	}
// 	if len(currentFrame) > 0 {
// 		frames = append(frames, currentFrame)
// 	}
// 	return frames
// }

// Change frame type return values to match the original code
// 0: IDR, 1: Slice
func DetermineFrameTypeH265(frame []NALUnitH265) uint8 {
	for _, nal := range frame {
		if nal.IsIDR {
			return 0 // IDR frame
		}
		if nal.IsSlice {
			return 1 // Slice frame
		}
	}
	return 2 // Other frame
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

	// Find NAL units by looking for start codes (0x00 0x00 0x00 0x01 or 0x00 0x00 0x01)
	for i := 0; i < len(data)-4; {
		// Look for 4-byte start code
		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x00 && data[i+3] == 0x01 {
			// Found start code, find the next one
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
			// Found 3-byte start code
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
		case 0, 1: // TRAIL_N, TRAIL_R - Trailing pictures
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
		case 16, 17, 18: // BLA_W_LP, BLA_W_RADL, BLA_N_LP - Broken link access
			nal.IsSlice = true
			nal.IsBLA = true
		case 19, 20: // IDR_W_RADL, IDR_N_LP - Instantaneous decoder refresh
			nal.IsSlice = true
			nal.IsIDR = true
		case 21: // CRA_NUT - Clean random access
			nal.IsSlice = true
			nal.IsCRA = true
		case 32: // VPS_NUT - Video parameter set
			nal.IsVPS = true
		case 33: // SPS_NUT - Sequence parameter set
			nal.IsSPS = true
		case 34: // PPS_NUT - Picture parameter set
			nal.IsPPS = true
		case 35: // AUD_NUT - Access unit delimiter
			// Access unit delimiter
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

func GroupNALUnitsIntoFramesH265(nalUnits []NALUnitH265) [][]NALUnitH265 {
	var frames [][]NALUnitH265
	var currentFrame []NALUnitH265

	for _, nal := range nalUnits {
		if nal.IsVPS || nal.IsSPS || nal.IsPPS {
			// Parameter sets can belong to the next frame or be standalone
			if len(currentFrame) > 0 && hasSliceInFrame(currentFrame) {
				frames = append(frames, currentFrame)
				currentFrame = []NALUnitH265{}
			}
			currentFrame = append(currentFrame, nal)
		} else if nal.IsSlice || nal.IsIDR || nal.IsCRA || nal.IsBLA {
			// This is a coded slice, add to current frame
			currentFrame = append(currentFrame, nal)

			// For simplicity, assume one slice per frame
			// In reality, H.265 can have multiple slices per frame
			if len(currentFrame) > 0 {
				frames = append(frames, currentFrame)
				currentFrame = []NALUnitH265{}
			}
		} else {
			// Other NAL units (SEI, AUD, etc.)
			currentFrame = append(currentFrame, nal)
		}
	}

	// Add any remaining frame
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

// func findNextStartCode(data []byte, start int) int {
// 	for i := start; i < len(data)-3; i++ {
// 		if data[i] == 0x00 && data[i+1] == 0x00 {
// 			if i+3 < len(data) && data[i+2] == 0x00 && data[i+3] == 0x01 {
// 				return i
// 			}
// 			if i+2 < len(data) && data[i+2] == 0x01 {
// 				return i
// 			}
// 		}
// 	}
// 	return -1
// }
