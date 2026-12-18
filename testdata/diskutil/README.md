# Answers of macOS's diskutil, made up

What `diskutil list -plist external physical` and `diskutil info -plist <disk>` print on macOS 26, with made-up disks, names, sizes and IDs. The format follows answers about throwaway disk images. No value comes from a real disk.

- `list-*.plist`: the external physical disks and their volumes
- `info-*.plist`: one whole disk. `info-reader.plist` is the SD card that the SD Card Reader lends, named after its INQUIRY strings, vendor "Flipper" and product "SD Card Reader"
