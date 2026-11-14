package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

func main() {
	doc, err := gltf.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	fmt.Printf("nodes=%d meshes=%d skins=%d materials=%d textures=%d images=%d animations=%d\n",
		len(doc.Nodes), len(doc.Meshes), len(doc.Skins), len(doc.Materials), len(doc.Textures), len(doc.Images), len(doc.Animations))
	if doc.Scene != nil {
		fmt.Printf("scene=%d roots=%v\n", *doc.Scene, doc.Scenes[*doc.Scene].Nodes)
	}
	for i := range doc.Nodes {
		n := doc.Nodes[i]
		fmt.Printf("node %-2d name=%-14q mesh=%v skin=%v children=%v t=%v r=%v s=%v\n",
			i, n.Name, n.Mesh, n.Skin, n.Children, n.Translation, n.Rotation, n.Scale)
	}
	for i := range doc.Meshes {
		m := doc.Meshes[i]
		for j := range m.Primitives {
			p := m.Primitives[j]
			keys := make([]string, 0, len(p.Attributes))
			for k := range p.Attributes {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			acc := doc.Accessors[p.Attributes["POSITION"]]
			pos, _ := modeler.ReadPosition(doc, acc, nil)
			fmt.Printf("mesh %d prim %d attrs=%v mode=%v mat=%v verts=%d min=%v max=%v\n",
				i, j, keys, p.Mode, p.Material, len(pos), acc.Min, acc.Max)
		}
	}
	for i := range doc.Skins {
		s := doc.Skins[i]
		fmt.Printf("skin %d joints=%v skeleton=%v ibm=%v\n", i, s.Joints, s.Skeleton, s.InverseBindMatrices)
	}
	for i := range doc.Materials {
		m := doc.Materials[i]
		fmt.Printf("material %d name=%q pbr=%+v\n", i, m.Name, m.PBRMetallicRoughness)
	}
	for i := range doc.Images {
		im := doc.Images[i]
		fmt.Printf("image %d name=%q mime=%q uri=%q\n", i, im.Name, im.MimeType, im.URI)
	}
	for i := range doc.Animations {
		a := doc.Animations[i]
		fmt.Printf("animation %d name=%q channels=%d\n", i, a.Name, len(a.Channels))
	}
}
