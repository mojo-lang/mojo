type Point {
    x: Int32 @1
}
type Grid {
    rows: [[Int32]] @7
    names: [[[String]]] @2
    points: [[Point]] @3
    more_points: [[Point]] @4
    blocks: [[[[Point]]]] @5
    prices: [[Float64]] @6 @ignore_empty
    flat: [Int32] @8
    ids: [[Int]] @9
    flags: [[Bool]] @10
    other: [Int32Values] @11
}
type Container {
    type Points {
        label: String @1
    }
    type Inner {
        values: [[Point]] @1
    }
    nested: Inner @1
    values: [[Point]] @2
    points: Points @3
}
type Matrix: [[Int32]]
interface Echo {
    @http.post("/echo/v1/grids:echo")
    batch_echo(rows: [[[Int32]]] @1 @http.body) -> [[[Int32]]]
    @http.get("/echo/v1/grids")
    list_grids() -> [[Int32]]
}

enum Color {
    unspecified @0
    red @1
    blue @2
}

type Grid2d {
    rows: [[Int32]] @1 = [[],[0,1]]
    colors: [[Color]] @2
    data: [[Bytes]] @3
}
