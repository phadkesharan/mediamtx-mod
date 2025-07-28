#!/bin/bash
# filepath: /home/sharanphadke/Documents/POCs/Mediamtx/mediamtx/VirtualCICamera/run_virtual_cameras.sh

if [ "$#" -lt 2 ]; then
    echo "Usage: $0 <num_cameras> <input_file>"
    exit 1
fi

NUM_CAMERAS=$1
INPUT_FILE=$2

for ((i=1; i<=NUM_CAMERAS; i++)); do
    echo "Starting virtual camera $i with input file $INPUT_FILE"
    go run . -cameraNumber "$i" -input "$INPUT_FILE" &
done

echo "Started $NUM_CAMERAS virtual cameras."