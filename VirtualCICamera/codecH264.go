package main

import (
	"bytes"
	"io"
	"os"
)

// H.264 NAL parsing
func ParseNALUnitsH264(file *os.File) ([]NALUnit, error) {
	// ...copy from test_streamer.go...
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
			nalUnit := parseNALUnitH264(nalData)
			nalUnits = append(nalUnits, nalUnit)
			i = nextStart
		} else if i < len(data)-3 && data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 {
			start := i
			nextStart := findNextStartCode(data, i+3)
			if nextStart == -1 {
				nextStart = len(data)
			}
			nalData := data[start:nextStart]
			nalUnit := parseNALUnitH264(nalData)
			nalUnits = append(nalUnits, nalUnit)
			i = nextStart
		} else {
			i++
		}
	}
	return nalUnits, nil
}

func parseNALUnitH264(data []byte) NALUnit {
	nal := NALUnit{Data: data}
	headerPos := 4
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x01 {
		headerPos = 4
	} else if len(data) >= 3 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 {
		headerPos = 3
	}
	if headerPos < len(data) {
		nalHeader := data[headerPos]
		nal.Type = nalHeader & 0x1F
		switch nal.Type {
		case 1:
			nal.IsSlice = true
		case 5:
			nal.IsIDR = true
			nal.IsSlice = true
		case 7:
			nal.IsSPS = true
		case 8:
			nal.IsPPS = true
		}
	}
	return nal
}

func GroupNALUnitsIntoFramesH264(nalUnits []NALUnit) [][]NALUnit {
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

func DetermineFrameTypeH264(frame []NALUnit) uint8 {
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

func findNextStartCode(data []byte, start int) int {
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
