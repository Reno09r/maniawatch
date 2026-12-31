package lazer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
)

// The lazer database, client.realm, is the only place that says what the files in files/ are called. There is no Realm
// library for Go, so this reads the little that is needed from the file itself: the names and hashes of a map set's files.
// The layout is from github.com/realm/realm-core, src/realm: node_header.hpp, group.cpp, cluster_tree.cpp, array_string.cpp.

// realmFile is a whole database in memory. A bad offset panics; mapSets turns that into an error.
type realmFile []byte

const maxDepth = 8 // each level holds up to 256 times more; running out of stack cannot be recovered from

// node is an array, the building block of the format. What it holds depends on its place.
type node struct {
	data    []byte
	size    int
	width   int  // of an element: bits, or bytes in short strings
	inner   bool // an inner node of a tree
	refs    bool // the elements are offsets of other nodes
	context bool
}

func (f realmFile) node(ref int64) node {
	h := f[ref : ref+8]
	return node{data: f[ref+8:], size: int(h[5])<<16 | int(h[6])<<8 | int(h[7]), width: 1 << (h[4] & 7) >> 1,
		inner: h[4]&0x80 != 0, refs: h[4]&0x40 != 0, context: h[4]&0x20 != 0}
}

func (n node) at(i int) int64 {
	if i < 0 || i >= n.size {
		panic("index out of range")
	}
	switch n.width {
	case 0:
		return 0
	case 1, 2, 4:
		return int64(n.data[i*n.width/8] >> (i * n.width % 8) & (1<<n.width - 1))
	case 8:
		return int64(int8(n.data[i]))
	case 16:
		return int64(int16(binary.LittleEndian.Uint16(n.data[2*i:])))
	case 32:
		return int64(int32(binary.LittleEndian.Uint32(n.data[4*i:])))
	}
	return int64(binary.LittleEndian.Uint64(n.data[8*i:]))
}

// key is an element of the row keys: unlike all other numbers they have no sign.
func (n node) key(i int) int64 {
	v := n.at(i)
	if n.width < 64 {
		v &= 1<<n.width - 1
	}
	return v
}

func (f realmFile) sub(n node, i int) node { return f.node(n.at(i)) }

// str is an element of a string column. The size of the longest string decides how the node keeps them.
func (f realmFile) str(n node, i int) string {
	switch {
	case !n.refs: // up to 63 bytes: elements of equal width, the last byte is how much of it is unused
		if n.width == 0 {
			return ""
		}
		b := n.data[i*n.width : (i+1)*n.width]
		return string(b[:max(0, n.width-1-int(b[n.width-1]))])
	case !n.context: // one block with the ends of the strings, each with a zero after it
		ends, from := f.sub(n, 0), int64(0)
		if i > 0 {
			from = ends.at(i - 1)
		}
		return strings.TrimSuffix(string(f.sub(n, 1).data[from:ends.at(i)]), "\x00")
	}
	if n.at(i) == 0 {
		return ""
	}
	b := f.sub(n, i)
	return strings.TrimSuffix(string(b.data[:b.size]), "\x00")
}

// table is the rows of a class: the leaves of its tree and where each column is in them.
type table struct {
	cols   map[string]int
	leaves []leaf
}

type leaf struct {
	node
	key  int64 // of the first row
	rows int
}

func (f realmFile) table(name string) table {
	top := f.node(int64(binary.LittleEndian.Uint64(f[8*(f[23]&1):])))
	names, tables := f.sub(top, 0), f.sub(top, 1)
	for i := 0; i < names.size; i++ {
		if f.str(names, i) != "class_"+name {
			continue
		}
		t := f.sub(tables, i)
		spec := f.sub(t, 0)
		out, cols, keys := table{cols: map[string]int{}}, f.sub(spec, 1), f.sub(spec, 5)
		for c := 0; c < cols.size; c++ {
			out.cols[f.str(cols, c)] = int(keys.at(c)&0xffff) + 1 // 0 is the keys of the rows
		}
		f.walk(t.at(2), 0, 0, &out.leaves)
		return out
	}
	panic("no table " + name)
}

func (f realmFile) walk(ref, key int64, depth int, out *[]leaf) {
	if depth > maxDepth {
		panic("a tree without an end")
	}
	n := f.node(ref)
	keys := n.at(0)
	if !n.inner {
		l := leaf{node: n, key: key, rows: int(keys >> 1)} // an odd number is not an offset but a value: rows go without gaps
		if keys&1 == 0 {
			l.rows = f.node(keys).size
		}
		*out = append(*out, l)
		return
	}
	for i := 3; i < n.size; i++ { // 1 is the depth, 2 the number of rows
		k := int64(i-3) << (8 * (n.at(1) >> 1))
		if keys != 0 {
			k = f.sub(n, 0).key(i - 3)
		}
		f.walk(n.at(i), key+k, depth+1, out)
	}
}

// each calls fn for every row with its key.
func (f realmFile) each(t table, fn func(l leaf, i int, key int64)) {
	for _, l := range t.leaves {
		for i := 0; i < l.rows; i++ {
			k := int64(i)
			if keys := l.at(0); keys&1 == 0 {
				k = f.node(keys).key(i)
			}
			fn(l, i, l.key+k)
		}
	}
}

func (f realmFile) list(ref int64, depth int) (out []int64) {
	if ref == 0 {
		return nil
	}
	if depth > maxDepth {
		panic("a tree without an end")
	}
	n := f.node(ref)
	if !n.inner {
		for i := 0; i < n.size; i++ {
			out = append(out, n.at(i))
		}
		return out
	}
	for i := 1; i < n.size-1; i++ { // the first is the offsets, the last the total
		out = append(out, f.list(n.at(i), depth+1)...)
	}
	return out
}

// mapSets is the files of every map set: the name in lower case with forward slashes → the hash, which is the name in files/.
func mapSets(path string) (out []map[string]string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 24 || !bytes.Equal(b[16:20], []byte("T-DB")) {
		return nil, errors.New("client.realm: not a Realm database")
	}
	defer func() { // the game may write while the file is read, and a future version may change the layout
		if e := recover(); e != nil {
			out, err = nil, fmt.Errorf("client.realm, format %d: %v", b[20+b[23]&1], e)
		}
	}()
	f := realmFile(b)
	hashes, usages := map[int64]string{}, map[int64][2]string{}
	files, named, sets := f.table("File"), f.table("RealmNamedFileUsage"), f.table("BeatmapSet")
	f.each(files, func(l leaf, i int, key int64) { hashes[key] = f.str(f.sub(l.node, files.cols["Hash"]), i) })
	f.each(named, func(l leaf, i int, key int64) {
		name := strings.ToLower(strings.ReplaceAll(f.str(f.sub(l.node, named.cols["Filename"]), i), `\`, "/"))
		usages[key] = [2]string{name, hashes[f.sub(l.node, named.cols["File"]).at(i)-1]} // a link is the key plus one, 0 is none
	})
	f.each(sets, func(l leaf, i int, _ int64) {
		m := map[string]string{}
		for _, k := range f.list(f.sub(l.node, sets.cols["Files"]).at(i), 0) {
			if u := usages[k]; len(u[1]) == 64 {
				m[u[0]] = u[1]
			}
		}
		out = append(out, m)
	})
	return out, nil
}
