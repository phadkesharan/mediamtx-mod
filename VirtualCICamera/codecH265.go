package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

// H.265 NAL parsing
func ParseNALUnitsH265(file *os.File) ([]NALUnit, error) {
	var nalUnits []NALUnit
	var buffer bytes.Buffer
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
	for i := 0; i < len(data)-4; {
		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x00 && data[i+3] == 0x01 {
			start := i
			nextStart := findNextStartCode(data, i+4)
			if nextStart == -1 {
				nextStart = len(data)
			}
			nalData := data[start:nextStart]
			nalUnit := parseNALUnitH265(nalData)
			nalUnits = append(nalUnits, nalUnit)
			i = nextStart
		} else if i < len(data)-3 && data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 {
			start := i
			nextStart := findNextStartCode(data, i+3)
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

func parseNALUnitH265(data []byte) NALUnit {
	nal := NALUnit{Data: data}
	headerPos := 4
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x01 {
		headerPos = 4
	} else if len(data) >= 3 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 {
		headerPos = 3
	}
	if headerPos+1 < len(data) {
		nalHeader := binary.BigEndian.Uint16(data[headerPos : headerPos+2])
		nal.Type = uint8((nalHeader >> 9) & 0x3F)
		// Only set IsSlice for types 0-21
		if nal.Type <= 21 {
			nal.IsSlice = true
		}
		if nal.Type == 19 || nal.Type == 20 {
			nal.IsIDR = true
		}
		if nal.Type == 33 {
			nal.IsSPS = true
		}
		if nal.Type == 34 {
			nal.IsPPS = true
		}
	}
	return nal
}

func GroupNALUnitsIntoFramesH265(nalUnits []NALUnit) [][]NALUnit {
	var frames [][]NALUnit
	var currentFrame []NALUnit
	for _, nal := range nalUnits {
		if nal.IsSPS || nal.IsPPS {
			if len(currentFrame) > 0 {
				frames = append(frames, currentFrame)
				currentFrame = []NALUnit{}
			}
			currentFrame = append(currentFrame, nal)
		} else if nal.IsSlice || nal.IsIDR {
			currentFrame = append(currentFrame, nal)
			if len(currentFrame) > 0 {
				frames = append(frames, currentFrame)
				currentFrame = []NALUnit{}
			}
		} else {
			currentFrame = append(currentFrame, nal)
		}
	}
	if len(currentFrame) > 0 {
		frames = append(frames, currentFrame)
	}
	return frames
}

func DetermineFrameTypeH265(frame []NALUnit) uint8 {
	for _, nal := range frame {
		if nal.IsIDR {
			return 1
		}
		if nal.IsSlice {
			return 2
		}
	}
	return 2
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
