# Unsparsed binary format

An unsparsed stream describes one sparse file. It stores the file's logical
size, then only its data extents. Uncovered byte ranges read as zeroes when
the original file is reconstructed, including holes before the first extent
or after the last one.

## Layout

All integers are big-endian. Signed integers are encoded in two's complement.

| Offset | Bytes | Type | Field |
| ------ | ----- | ---- | ----- |
| 0 | 8 | Bytes | Magic: `89 55 4e 53 50 52 53 0a` (`0x89`, ASCII `UNSPRS`, newline) |
| 8 | 2 | Unsigned | Format version: `1` |
| 10 | 2 | Unsigned | Reserved flags: `0` for version 1 |
| 12 | 8 | Signed | Apparent size in bytes, including holes |

The 20-byte header is followed by zero or more extents. The offsets in the
next table are relative to the start of each extent.

| Offset | Bytes | Type | Field |
| ------ | ----- | ---- | ----- |
| 0 | 8 | Signed | Offset of the data in the reconstructed file |
| 8 | 8 | Signed | Size of the data in bytes |
| 16 | Size | Bytes | Data, exactly as stored in the extent |

There is no extent count, padding, or end marker. EOF at the next extent
boundary ends the stream.

## Validity

- The magic must match, the version must be supported, and the apparent size
  must be non-negative. Version 1 requires zero flags.
- Offsets and sizes must be non-negative. Extents must be ordered by offset
  and must not overlap. The next offset must be at least the previous offset
  plus the previous size. Adjacent extents are valid.
- Each extent must fit within the apparent size: its offset must not exceed
  that size, and its size must not exceed the apparent size minus its offset.
- Partial headers and incomplete data payloads are invalid. A header with no
  extents represents a file consisting entirely of holes, or an empty file
  if its apparent size is zero.

## Worked example

This 38-byte stream describes a six-byte file. It stores only the two bytes
`41 42` (ASCII `AB`) at offset 2.

```hex
89 55 4e 53 50 52 53 0a
00 01
00 00
00 00 00 00 00 00 00 06
00 00 00 00 00 00 00 02
00 00 00 00 00 00 00 02
41 42
```

The first four lines are the magic, version, flags, and apparent size.
The next two lines are the extent offset and size. The reconstructed bytes
are `00 00 41 42 00 00`; the leading and trailing runs of zeroes are holes.

## Versioning and compatibility

The current writer emits version 1 with all flags clear. The current reader
rejects other versions and any nonzero flags rather than guessing how to
interpret them. Do not change the layout or meaning of existing version 1
streams. An incompatible layout needs a new version, and any newly defined
flags require explicit reader support.
