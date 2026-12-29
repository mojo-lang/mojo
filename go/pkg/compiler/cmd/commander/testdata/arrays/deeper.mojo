type NamedGrid = [[Int32]]

type Triple {
    rows: [[[[Point]]]] @1
    names: [[[[String]]]] @2
    nums: [[Int32]] @3
    aliased: NamedGrid @5
}

type Mixed {
    local: [[Point]] @1
    remote: [[mojo.geom.Point]] @2
    deeper: [[[[[Int32]]]]] @3
}
