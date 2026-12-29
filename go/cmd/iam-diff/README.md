# IAM 清单与发布检查

为接口添加 `@iam.protected` 后，`mojo build -t api .` 和 `mojo build -t service .` 都会在 `service-go/iam/` 写入同一组私有清单。服务端还会生成 Go 方法表和 `svc.IAMDataRequirements`。只有审查工具读取 JSON，运行时使用编译进服务的声明。请将这个目录与公开 OpenAPI、客户端安装包分开存放。

## 声明

```mojo
type Book {
    title: String @1 @alias("display_title") @iam.field("resource.title")
    notes: String @2 @http.sensitive
}

@iam.protected
interface Catalog {
    @http.get("/books/{id}")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("library:book/read")
    @iam.capabilities("rows,fields,mask")
    get_book(id: String @1) -> Book
}
```

每个受管方法都要声明访问类别、允许凭据和资源动作或解析规则。个人令牌试连使用 `@iam.access("self")` 和 `@iam.credential("pat")`，具体试连规则仍由服务端校验。生成客户端只对所有 HTTP 绑定均为 GET 或 HEAD 的方法保留服务发现重试。受管 HTTP 客户端禁用重定向，生成器创建的 gRPC 连接禁用配置重试。使用自带连接、传输或中间件时，调用方也要确保凭据不被重放。

* `<完整服务名>.json` 记录 RPC、全部 HTTP 绑定、访问类别、凭据与要求。
* `fields/<完整服务名>.json` 记录每个方法的执行能力、请求及响应字段路径、逐级编号、JSON 路径、完整类型、多值性和敏感标记。敏感标记和多值性沿路径向下传递。递归字段只记录引用边界。
* 只有显式登记 `@iam.field` 的静态叶子才有可信键。示例中 `title` 的 JSON 名为 `displayTitle`，`notes` 保持关闭。登记本身不授予读取权。
* 支持的能力包括 `rows`、`fields`、`filter`、`sort`、`mask` 和 `count`。如方法声明执行能力且含动态 `Object`，还需声明 `fields` 和带版本的映射，例如 `@iam.dynamic("unitable.columns.v1")`。应用按该版本提供实际列映射，未识别的列保持关闭。`svc.IAMDataRequirements(method)` 接受原始 Mojo 方法名并返回映射、按字典序排列的能力和是否声明了执行要求。缺少要求时不能据此放行受限查询。

## 发布前比对

在 Mojo 的 `go/` 下执行以下命令，将路径替换为上一版和候选版的清单目录。候选版应从干净的输出目录生成，以识别整体移除的服务。

```sh
go build -o /tmp/iam-diff ./cmd/iam-diff
/tmp/iam-diff /path/previous/service-go/iam /path/current/service-go/iam
```

旧版只有方法清单时可直接升级。启用字段清单后，每个服务都要有对应字段文件。审查输出中的 `changedFields` 按 RPC、方向和逐级编号定位变动。退出码 0 表示检查通过，1 表示存在冲突或方法未分类，2 表示输入无效或引用失效。类型或多值性变更、删除敏感标记、撤销可信键、重复 JSON 别名和失效引用会阻止发布。

应用可在 `references/<完整服务名>.json` 提供已使用的静态字段引用，即使没有上一版输出，生成时也能检查类型和引用。以下示例假设包名为 `sample`。

```json
{
  "version": 1,
  "service": "sample.Catalog",
  "references": [{
    "rpc": "/sample.Catalog/get_book",
    "direction": "response",
    "key": "resource.title",
    "type": "mojo.core.String",
    "many": false
  }]
}
```
