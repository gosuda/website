---
id: e80ed40ea024585819cc03207d51db23
author: snowmerak
title: Vibrant Bitmap
description: From the concept of database bitmap indexes to the operating principles of Roaring Bitmap and its usage in the Go language. This document examines bitmap optimization for the efficient processing of large-scale datasets.
language: en
date: 2025-09-08T13:30:39.840979719Z
path: /blog/posts/vibrant-bitmap-z1743872f
category: database
---

## What Is a Bitmap?

> In this context, a bitmap is a type of index. If you entered this page expecting graphics, you may press the back button.

### Basic Concept

A bitmap is a form of indexing technique in databases. It represents the values of a specific column as an element or form of a bit array or vector, wherein each bit indicates whether a specific value exists for that column. Therefore, its most fundamental form assigns a bit index to each row and represents presence or absence using 0 and 1.

For example, suppose there is a table with a gender column. Assume this table has 5 rows, and the values of the gender column are as follows:

1. Male
2. Female
3. Male
4. Female
5. Other

In this case, the bitmap index for the gender column can be represented as follows:

- Male: 10100
- Female: 01010
- Other: 00001

### So Where Is It Actually Used?

Therefore, everyone will likely recognize that it is not intended merely to represent the example above. To use a bitmap index properly, consider the following case.

```SQL
CREATE TABLE IF NOT EXISTS Users (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    active BOOLEAN,
    sex BOOLEAN,
    age INT
);
```

Assume this table contains 1,000,000 rows. Further assume that the following query is executed.

```SQL
SELECT * FROM Users WHERE active = TRUE AND SEX = TRUE;
```

This query finds rows in which both the active and sex columns are TRUE. The fastest method to locate rows satisfying the condition that both columns are TRUE is to utilize a bitwise AND operation.

- Suppose the bitmap index for the active column, `1100110011...` (an array of 1,000,000 bits), is pre-indexed, and
- Suppose the bitmap index for the sex column, `1010101010...` (an array of 1,000,000 bits), is pre-indexed.

By performing a bitwise AND operation on the two bitmap indexes, one can rapidly find the rows where both columns are TRUE. Because it is a simple bitwise operation, results can be obtained significantly faster than through other index scans.

### Trade-offs

Although bitmap indexes can be highly efficient, they involve several trade-offs. There are many other disadvantages, but only one will be addressed at this point.

Specifically, bitmap indexes are better suited for low cardinality (that is, when the number of possible values in a column is small). Using a bitmap index on a column with high cardinality can cause the bitmap to become extremely large.

When a bitmap index is applied to a high-cardinality column, a separate bitmap must be generated for each unique value, which may require substantial storage space. For instance, if a column contains 1,000,000 unique values, 1,000,000 bitmaps must be created, which can be extremely inefficient.

## Therefore, What We Do

As a replacement for bitmaps struggling with high cardinality, one can utilize Roaring Bitmap. Although Roaring Bitmap possesses several characteristics, its primary foundational philosophy and defining trait is `maximizing both compression ratio and computational speed by dynamically selecting the most suitable storage method according to data density`.

### Basic Concept of Roaring Bitmap

#### Two-Level Indexing

To store a single integer, Roaring Bitmap first performs the following two steps. Although termed two-level indexing, it may simply be conceptualized as a two-dimensional array.

- Extracting the upper 16 bits: The upper 16 bits of the integer are extracted and used as an index. This serves as the index of the outer array in a two-dimensional array with a total length of 65536. This array stores the addresses of the containers described below.
- Extracting the lower 16 bits: The lower 16 bits of the integer are extracted and used as the position within the container.

#### Containers

As in the analogy above, this container corresponds to the inner array of the two-dimensional array. However, unlike the structure for the upper 16 bits, the internal structure of this container varies depending on the amount of data contained within it. Roaring Bitmap supports the following 3 types of containers.

- Array Container: This container is used when the amount of data stored inside is small. Specifically, it is used when storing 4096 or fewer elements. This container is implemented simply as a sorted array of integers. Elements can be located via binary search.
- Bitmap Container: This container is used when the amount of data stored inside is large. Specifically, it is used when storing more than 4096 elements. This container is implemented as a 65536-bit (8192-byte) bitmap. Each bit indicates whether the integer at that position exists.
- Run Container: This container is used when storing consecutive ranges of integers. For example, it is efficient when storing consecutive integers such as 1, 2, 3, 4, and 5. This container is implemented as a list of (start value, length) pairs. What if all values are present? Since that simply means every value from beginning to end exists, only a single pair, (0, 65536), needs to be stored.

This approach enables Roaring Bitmap to utilize memory with exceptional efficiency and provide optimal performance across varying data densities.

### Features of Roaring Bitmap

#### Basic Features

Roaring Bitmap provides the following basic features.

- Insertion: Adds a new integer to the bitmap. During this process, an appropriate container may be selected, or a container may be converted as necessary.
- Deletion: Removes an existing integer from the bitmap. During this process as well, appropriate handling is performed according to the state of the container.
- Lookup: Checks whether a specific integer exists in the bitmap. This process is executed with high speed.

#### Set Operations

Roaring Bitmap also supports the following set operations.

- Union: Generates a new bitmap containing all elements from both bitmaps.
- Intersection: Generates a new bitmap containing only the elements present in both bitmaps.
- Symmetric Difference: Generates a new bitmap containing elements present in only one of the two bitmaps.

These operations are optimized according to the container types of the bitmaps and are executed rapidly.

### In the Go Language

In the Go language, Roaring Bitmap can be readily utilized via the `github.com/RoaringBitmap/roaring` package. This package provides all features of Roaring Bitmap and is optimized to align with the characteristics of the Go language.

#### Installation

```bash
go get github.com/RoaringBitmap/roaring/v2
```

#### Usage Example

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2"
)

func main() {
	b1 := roaring.BitmapOf(1, 2, 3, 4)     // Initialize with 1, 2, 3, 4
	b2 := roaring.BitmapOf(2, 4, 6, 8, 12) // Initialize with 2, 4, 6, 8, 12

	b1.Add(5)  // Add 5
	b2.Add(10) // Add 10

	b2.Remove(12) // Remove 12

	and := roaring.FastAnd(b1, b2)
	or := roaring.FastOr(b1, b2)

	// Because bitmap operations mutate the original, create a clone for use
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

```shell
2025/09/08 22:16:27 and result: [2 4]
2025/09/08 22:16:27 or result: [1 2 3 4 5 6 8 10]
2025/09/08 22:16:27 xor result: [1 3 5 6 8 10]
```

Key features not shown in the example code above include:

- `Contains(x uint32) bool`: Checks whether a specific value exists in the bitmap
- `GetCardinality() uint64`: Returns the number of elements contained in the bitmap
- `Rank(x uint32) uint64`: Returns the number of elements less than or equal to a specific value
- `ToBytes() ([]byte, error)`: Serializes the bitmap into a byte slice
- `FromBytes(data []byte) error`: Restores the bitmap from a byte slice
- `Clone() *Bitmap`: Creates a clone of the bitmap
- `Clear()`: Clears the bitmap
- `NextValue(x uint32) int64`: Returns the next element greater than or equal to x
- `PreviousValue(x uint32) int64`: Less than x or
- `Maximum() uint32`: Returns the largest element in the bitmap
- `Minimum() uint32`: Returns the smallest element in the bitmap

These features are available. For detailed information, please refer to the [official documentation](https://pkg.go.dev/github.com/RoaringBitmap/roaring/v2).

For reference, the roaring package internally includes a package that supports not only uint32 but also uint64. Because it provides nearly identical interfaces, it can be used as a direct replacement.

```go
package main

import (
	"log"

	"github.com/RoaringBitmap/roaring/v2/roaring64"
)

func main() {
	b1 := roaring64.BitmapOf(1, 2, 3, 4)     // Initialize with 1, 2, 3, 4
	b2 := roaring64.BitmapOf(2, 4, 6, 8, 12) // Initialize with 2, 4, 6, 8, 12

	b1.Add(5)  // Add 5
	b2.Add(10) // Add 10

	b2.Remove(12) // Remove 12

	and := roaring64.FastAnd(b1, b2)
	or := roaring64.FastOr(b1, b2)

	// Because bitmap operations mutate the original, create a clone for use
	xor := b1.Clone()
	xor.Xor(b2)

	log.Printf("and result: %v", and.ToArray())
	log.Printf("or result: %v", or.ToArray())
	log.Printf("xor result: %v", xor.ToArray())
}
```

### Conclusion

Roaring Bitmap is a powerful tool capable of efficiently storing and manipulating high-cardinality integer sets. In the Go language, using the `github.com/RoaringBitmap/roaring` package allows all features of Roaring Bitmap to be readily utilized. Through various container types and optimized operations, this package maximizes memory usage efficiency and performance. Efficient data processing can be implemented using Roaring Bitmap across diverse domains such as database indexing, log analysis, and statistical computation.

Roaring Bitmap exhibits particularly high performance on large-scale datasets and can be usefully employed in a wide range of applications. Combined with the concise and efficient syntax of the Go language, Roaring Bitmap provides developers with a powerful instrument. Alongside the continued advancement of Roaring Bitmap, additional features and optimizations are anticipated in the future.

> If you ask why I did this, it was for per-tag indexing and fast union operations in a time-series database.
