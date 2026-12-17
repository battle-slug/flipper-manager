# Responses recorded from a real Flipper Zero, firmware 1.5.1

- `banner.bin`: what the console sends after DTR drops and rises, up to the prompt
- `device_info.bin`, `loader_info_none.bin`, `unknown_command.bin`: the echoed command, its output and the next prompt
- `frame_desktop.bin`, `frame_menu.bin`, `frame_menu_moved.bin`: screen frames, 1,024 bytes each, horizontal

Everything that describes the recorded device is replaced with made-up values: name, hardware ID and details, region, timestamp and Bluetooth address.
