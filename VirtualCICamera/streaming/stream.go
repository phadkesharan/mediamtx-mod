package streaming

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
	"net"
	"os"
	"time"
)

type MediaHeader struct {
	MagicCode          uint32   // 4 bytes - Protocol identifier
	HeaderVersion      uint8    // 1 byte - Header format version
	ProductType        uint8    // 1 byte - Product/device type
	MediaFrmLen        uint32   // 4 bytes - Media data length
	TimeStampSec       uint32   // 4 bytes - Timestamp seconds
	TimeStampMsec      uint16   // 2 bytes - Timestamp milliseconds
	Blank              uint8    // 1 byte - Reserved for future use
	StreamType         uint8    // 1 byte - Stream type identifier // 0: Video, 1: Audio, 2: Invalid
	CodecType          uint8    // 1 byte - Video codec (H.264/H.265)
	FPS                uint8    // 1 byte - Frames per second
	FrmType            uint8    // 1 byte - Frame type (I/P/B)
	VidResolution      uint8    // 1 byte - Video resolution code
	VidFormat          uint8    // 1 byte - Video format
	ScanType           uint8    // 1 byte - Progressive/Interlaced
	PlayBackStatus     uint8    // 1 byte - Playback status
	VidLoss            uint8    // 1 byte - Video loss indicator
	AudSampleFrq       uint16   // 2 bytes - Audio sample frequency
	PlaybackSynNum     uint8    // 1 byte - Playback sync number
	ReserveByte        [4]uint8 // 4 bytes - Reserved                    |
	PreReserveMediaLen uint32   // 4 bytes - Pre-reserved media length   | Total 8 bytes reserved
	CameraSeqNo        uint16   // 2 bytes - Camera sequence number
	FrameHeaderSize    uint8    // 1 byte - Size of the frame header (40 bytes)
}

func StreamVideo(inputFile string, fps, cameraNumber int, codec string, loop, verbose bool, conn net.Conn, stopLiveStreamCh chan bool) {
	file, err := os.Open(inputFile)
	if err != nil {
		log.Fatal("Error opening input file:", err)
	}
	defer file.Close()

	frameDuration := time.Duration(1000/fps) * time.Millisecond
	frameNum := 0

	for {
		if frameNum > 0 && loop {
			file.Seek(0, 0)
		}
		var nalUnitsH264 []NALUnitH264
		var nalUnitsH265 []NALUnitH265
		if codec == "h264" {
			nalUnitsH264, err = ParseNALUnitsH264(file)
		} else {
			nalUnitsH265, err = ParseNALUnitsH265(file)
		}
		if err != nil {
			if err == io.EOF {
				if loop {
					log.Println("End of file reached, looping...")
					continue
				} else {
					log.Println("End of file reached, stopping...")
					break
				}
			}
			log.Fatal("Error parsing NAL units:", err)
		}
		if codec == "H264" && len(nalUnitsH264) == 0 {
			if loop {
				continue
			} else {
				break
			}
		}
		if codec == "H265" && len(nalUnitsH265) == 0 {
			if loop {
				continue
			} else {
				break
			}
		}

		var framesH264 [][]NALUnitH264
		var framesH265 [][]NALUnitH265

		if codec == "h264" {
			framesH264 = GroupNALUnitsIntoFramesH264(nalUnitsH264)
			log.Printf("Parsed %d NAL units into %d frames", len(nalUnitsH264), len(framesH264))
		} else {
			framesH265 = GroupNALUnitsIntoFramesH265(nalUnitsH265)
			log.Printf("Parsed %d NAL units into %d frames", len(nalUnitsH265), len(framesH265))
		}
		startTime := time.Now()

		if codec == "h264" {
			for i, frame := range framesH264 {
				currentFrameNum := frameNum + i
				var frameType uint8
				frameType = DetermineFrameTypeH264(frame)
				var frameData bytes.Buffer
				for _, nal := range frame {
					frameData.Write(nal.Data)
				}
				frameTime := startTime.Add(time.Duration(currentFrameNum) * frameDuration)
				header := MediaHeader{
					MagicCode:          0x000001ff,
					HeaderVersion:      1,
					ProductType:        2,
					MediaFrmLen:        uint32(frameData.Len()) + 40,
					TimeStampSec:       uint32(frameTime.Unix()),
					TimeStampMsec:      uint16(frameTime.Nanosecond() / 1e6),
					Blank:              0xff, // Placeholder for blank field
					StreamType:         0,
					CodecType:          map[string]uint8{"h264": 2, "h265": 5}[codec],
					FPS:                uint8(fps),
					FrmType:            frameType,
					VidResolution:      5,
					VidFormat:          1,
					ScanType:           0,
					PlayBackStatus:     0,
					VidLoss:            0,
					AudSampleFrq:       48000,
					PlaybackSynNum:     0,
					ReserveByte:        [4]uint8{},
					PreReserveMediaLen: 0,
					CameraSeqNo:        uint16(cameraNumber),
					FrameHeaderSize:    40,
				}

				var packet bytes.Buffer
				binary.Write(&packet, binary.LittleEndian, header)
				packet.Write(frameData.Bytes())
				_, err := conn.Write(packet.Bytes())
				if err != nil {
					// log.Fatal("Error sending frame:", err)
					log.Printf("Error sending frame:", err)
					return
				}
				if verbose || frameType == 0 {
					frameTypeStr := map[uint8]string{0: "I-frame", 1: "P-frame", 2: "B-frame"}[frameType]
					log.Printf("Sent frame %d: %s, %d bytes, %d NAL units", currentFrameNum, frameTypeStr, frameData.Len(), len(frame))
				}

				select {
				case <-stopLiveStreamCh:
					log.Println("Received stop signal, stopping stream")
					return
				default:
				}

				time.Sleep(frameDuration)
			}
		}

		if codec == "h265" {
			for i, frame := range framesH265 {
				currentFrameNum := frameNum + i
				var frameType uint8
				frameType = DetermineFrameTypeH265(frame)
				var frameData bytes.Buffer
				for _, nal := range frame {
					frameData.Write(nal.Data)
				}
				frameTime := startTime.Add(time.Duration(currentFrameNum) * frameDuration)
				header := MediaHeader{
					MagicCode:          0x000001ff,
					HeaderVersion:      1,
					ProductType:        2,
					MediaFrmLen:        uint32(frameData.Len()) + 40,
					TimeStampSec:       uint32(frameTime.Unix()),
					TimeStampMsec:      uint16(frameTime.Nanosecond() / 1e6),
					Blank:              0xff, // Placeholder for blank field
					StreamType:         0,
					CodecType:          map[string]uint8{"h264": 2, "h265": 5}[codec],
					FPS:                uint8(fps),
					FrmType:            frameType,
					VidResolution:      5,
					VidFormat:          1,
					ScanType:           0,
					PlayBackStatus:     0,
					VidLoss:            0,
					AudSampleFrq:       48000,
					PlaybackSynNum:     0,
					ReserveByte:        [4]uint8{},
					PreReserveMediaLen: 0,
					CameraSeqNo:        uint16(cameraNumber),
					FrameHeaderSize:    40,
				}

				var packet bytes.Buffer
				binary.Write(&packet, binary.LittleEndian, header)
				packet.Write(frameData.Bytes())
				_, err := conn.Write(packet.Bytes())
				if err != nil {
					// log.Fatal("Error sending frame:", err)
					log.Printf("Error sending frame: %v", err)
					return
				}
				if verbose || frameType == 0 {
					frameTypeStr := map[uint8]string{0: "I-frame", 1: "P-frame", 2: "B-frame"}[frameType]
					log.Printf("Sent frame %d: %s, %d bytes, %d NAL units", currentFrameNum, frameTypeStr, frameData.Len(), len(frame))
				}

				select {
				case <-stopLiveStreamCh:
					log.Println("Received stop signal, stopping stream")
					return
				default:
				}

				time.Sleep(frameDuration)
			}
		}

		if codec == "h264" {
			frameNum += len(framesH264)
		} else if codec == "h265" {
			frameNum += len(framesH265)
		}
		if !loop {
			break
		}
	}
	log.Printf("Streaming completed. Total frames sent: %d", frameNum)
}
