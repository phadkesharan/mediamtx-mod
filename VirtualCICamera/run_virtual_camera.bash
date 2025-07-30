#!/bin/bash
# filepath: /home/sharanphadke/Documents/POCs/Mediamtx/mediamtx/VirtualCICamera/run_virtual_cameras.sh

if [ "$#" -lt 3 ]; then
    echo "Usage: $0 <num_cameras> <input_file> <codec h264|h265>"
    exit 1
fi

NUM_CAMERAS=$1
INPUT_FILE=$2
CODEC=$3

for ((i=1; i<=NUM_CAMERAS; i++)); do
    echo "Starting virtual camera $i with input file $INPUT_FILE and codec $CODEC"
    go run . -cameraNumber "$i" -input "$INPUT_FILE" -codec "$CODEC" &
done

echo "Started $NUM_CAMERAS virtual cameras."