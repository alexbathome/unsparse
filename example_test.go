package unsparse_test

import (
	"bytes"
	"fmt"

	"github.com/alexbathome/unsparse"
)

func ExampleBuffer() {
	// Only the written range needs storage, even for a 1 GiB buffer.
	buf := unsparse.NewBuffer(1 << 30)
	if _, err := buf.WriteAt([]byte("data"), 1024); err != nil {
		panic(err)
	}
	start, end, err := buf.NextData(0)
	if err != nil {
		panic(err)
	}
	fmt.Println(start, end)
	// Output: 1024 1028
}

func ExampleUnsparse() {
	src := unsparse.NewBuffer(4096)
	if _, err := src.WriteAt([]byte("hello"), 512); err != nil {
		panic(err)
	}

	var packed bytes.Buffer
	if err := unsparse.Unsparse(&packed, src); err != nil {
		panic(err)
	}

	// Inspect the apparent size without unpacking the file.
	header, err := unsparse.ReadHeader(bytes.NewReader(packed.Bytes()))
	if err != nil {
		panic(err)
	}
	fmt.Println(header.ApparentSize)
	fmt.Println(int64(packed.Len()) < header.ApparentSize)
	// Output:
	// 4096
	// true
}

func ExampleSparse() {
	src := unsparse.NewBuffer(6)
	if _, err := src.WriteAt([]byte("GO"), 2); err != nil {
		panic(err)
	}
	var packed bytes.Buffer
	if err := unsparse.Unsparse(&packed, src); err != nil {
		panic(err)
	}

	// Restoring the file leaves holes on either side of the data.
	var dst unsparse.Buffer
	if err := unsparse.Sparse(&dst, &packed); err != nil {
		panic(err)
	}
	data := make([]byte, dst.Size())
	if _, err := dst.ReadAt(data, 0); err != nil {
		panic(err)
	}
	fmt.Printf("%q\n", data)
	// Output: "\x00\x00GO\x00\x00"
}
