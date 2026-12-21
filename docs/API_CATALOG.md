# YunExpress OpenAPI Catalog

Generated from internal/spec/catalog.json by cmd/yunexpress-gen. Do not edit by hand.

## Summary

- Total endpoints: 68
- Services: 8

| Service | Endpoints |
| --- | ---: |
| Direct | 11 |
| Issue | 15 |
| File | 1 |
| Tracking | 8 |
| Fee | 3 |
| Basic | 8 |
| B2B | 12 |
| Return | 10 |

## Endpoints

| Service | SubCategory | Method | Path | Name | Go Method | Required query/body fields | Error code count | Doc link |
| --- | --- | --- | --- | --- | --- | --- | ---: | --- |
| Direct | 订单修改 | POST | `/v1/order/cancel` | 撤销运单 | `Direct.CancelOrder` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=10&id=1659088998631178242) |
| Direct | 订单修改 | POST | `/v1/order/hold` | 拦截运单 | `Direct.HoldOrder` | `remark, waybill_number` | 6 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=10&id=1659093373613211650) |
| Direct | 订单查询 | GET | `/v1/order/info/get` | 查询运单详情 | `Direct.GetOrderInfo` | `order_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=5&id=1659006512874094594) |
| Direct | 面单打印 | GET | `/v1/order/label/get` | 获取运单标签 | `Direct.GetOrderLabel` | `order_number` | 7 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=15&id=1659094586882752513) |
| Direct | 订单查询 | POST | `/v1/order/last-mile/get` | 查询运单末端派送商 | `Direct.GetLastMile` | `waybill_numbers` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=5&id=1659021160662925314) |
| Direct | 订单创建 | POST | `/v1/order/package/create` | 单票寄件 | `Direct.CreatePackage` | `declaration_info, packages, product_code, receiver` | 109 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=16&id=1659033029213650946) |
| Direct | 面单打印 | GET | `/v1/order/pod/get` | 获取签收证明 | `Direct.GetPOD` | `order_number` | 6 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=15&id=1784870850765127682) |
| Direct | 订单查询 | GET | `/v1/order/sender/get` | 查询发件人 | `Direct.GetSender` | `order_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=5&id=1659010260304363522) |
| Direct | 面单打印 | GET | `/v1/order/shipping-docs/get` | 获取发货证明 | `Direct.GetShippingDoc` | `order_number` | 6 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=15&id=1784825476041175041) |
| Direct | 订单修改 | POST | `/v1/order/weight/modify` | 修改运单预报重量 | `Direct.ModifyOrderWeight` | `waybill_number, weight` | 9 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=10&id=1659087749001216002) |
| Direct | 订单创建 | POST | `/v1/pickup/get` | 查询自提点列表 | `Direct.GetPickupPoints` | `address_lines, city, country_code, postal_code, product_code, weight` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=16&id=1860940741086253079) |
| Issue | 异常处理 | POST | `/v1/issue/change-waybill-number` | 换单 | `Issue.ChangeWaybillNumber` | `change_number_type, type, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936318587265025) |
| Issue | 异常处理 | POST | `/v1/issue/customer-feedback` | 客户反馈 | `Issue.CustomerFeedback` | `handling_plan, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860940741086253060) |
| Issue | 异常处理 | POST | `/v1/issue/feedback` | 申报申诉、资料上传 | `Issue.Feedback` | `file_ids, type, waybill_numbers` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936304402128897) |
| Issue | 服务查询 | GET | `/v1/issue/get-options` | 查询质控异常工单的可选方案 | `Issue.GetOptions` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=23&id=1860940741086253058) |
| Issue | 服务查询 | GET | `/v1/issue/get-order-detail` | 查询工单详情 | `Issue.GetIssueOrderDetail` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=23&id=1860940741086253085) |
| Issue | 服务查询 | GET | `/v1/issue/get-receive-address` | 查询客户揽收地址 | `Issue.GetReceiveAddress` | - | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=23&id=1860936255140028418) |
| Issue | 异常处理 | POST | `/v1/issue/handle` | 指定指令通用接口 | `Issue.Handle` | `handle_type, type, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936285213188098) |
| Issue | 异常处理 | POST | `/v1/issue/modify-declaration-info` | 修改申报信息 | `Issue.ModifyDeclarationInfo` | `declaration_info, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860940741086253093) |
| Issue | 异常处理 | POST | `/v1/issue/re-forecast` | 重新预报 | `Issue.ReForecast` | `address_lines, city, declaration_info, first_name, phone_number, postal_code, province, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936650352201729) |
| Issue | 异常处理 | POST | `/v1/issue/read` | 标记已读 | `Issue.MarkRead` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936294147055618) |
| Issue | 异常处理 | POST | `/v1/issue/release` | 放行 | `Issue.Release` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936276694556674) |
| Issue | 异常处理 | POST | `/v1/issue/retry-delivery` | 重派 | `Issue.RetryDelivery` | `retry_type, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936660611469314) |
| Issue | 异常处理 | POST | `/v1/issue/return-supply` | 退回补充 | `Issue.ReturnSupply` | `return_type, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936325302345730) |
| Issue | 异常处理 | POST | `/v1/issue/select-solution` | 选择方案 | `Issue.SelectSolution` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860940741086253059) |
| Issue | 异常处理 | POST | `/v1/issue/warehouse-process` | 增值服务 | `Issue.WarehouseProcess` | `extra_code, waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=24&id=1860936311465336833) |
| File | 文件上传 | POST | `/v1/file/upload` | 文件上传 | `File.Upload` | `file` | 3 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=88&classify=41&id=1860936267924267010) |
| Tracking | 轨迹查询 | GET | `/v1/track-service/getAllForOPenApi` | 查询运单轨迹（查询全程轨迹） | `Tracking.GetAllTrack` | `order_number` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=12&id=1860940741086253121) |
| Tracking | 轨迹查询 | GET | `/v1/track-service/info/get` | 查询运单轨迹 | `Tracking.GetTrack` | `order_number` | 7 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=12&id=1659096723134054402) |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/subscribe-by-order` | 按运单号订阅轨迹 | `Tracking.SubscribeByOrder` | `subscribe_type, waybill_numbers` | 14 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1659101004897681410) |
| Tracking | 轨迹订阅 | GET | `/v1/track-service/subscribe-by-order/get` | 获取按运单号轨迹订阅的数据 | `Tracking.GetSubscribeByOrderData` | `waybill_numbers` | 14 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1659104884893122562) |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/subscribe-by-shipping` | 按物流产品订阅轨迹 | `Tracking.SubscribeByShipping` | `subscribe_products, subscribe_type` | 11 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1659152846092468226) |
| Tracking | 轨迹订阅 | GET | `/v1/track-service/subscribe-by-shipping/get` | 获取物流产品订阅轨迹的数据 | `Tracking.GetSubscribeByShippingData` | `product_code` | 7 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1661202427904417794) |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/unsubscribe-by-order` | 按运单号取消轨迹订阅 | `Tracking.UnsubscribeByOrder` | `waybill_numbers` | 14 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1659103817333702657) |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/unsubscribe-by-shipping` | 按物流产品取消轨迹订阅 | `Tracking.UnsubscribeByShipping` | `subscribe_products` | 10 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=87&classify=13&id=1659364516941234178) |
| Fee | 账单查询 | GET | `/v1/bill/details/list` | 获取账单明细列表 | `Fee.ListBillDetails` | `bill_code, bill_type, page_no, page_size` | 3 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=41&classify=21&id=1780877295864381442) |
| Fee | 运费查询 | GET | `/v1/order/fee-details/get` | 获取运单扣费详情 | `Fee.GetFeeDetails` | `waybill_number` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=41&classify=18&id=1659012280482496513) |
| Fee | 运费试算 | GET | `/v1/price-trial/get` | 试算物流运费 | `Fee.TrialPrice` | `country_code, weight` | 17 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=41&classify=17&id=1658756304147808257) |
| Basic | 基础信息 | GET | `/v1/basic-data/countries/getlist` | 查询国家简码 | `Basic.ListCountries` | - | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=1&id=1658744088551981058) |
| Basic | 基础信息 | GET | `/v1/basic-data/products/getlist` | 查询物流产品 | `Basic.ListProducts` | - | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=1&id=1658747700095188994) |
| Basic | 报关资料 | POST | `/v1/batch/cancel` | 作废报关批次 | `Basic.CancelDeclarationBatch` | `batch_code` | 1 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=79&id=1860940741086253126) |
| Basic | 报关资料 | POST | `/v1/batch/upload` | 上传报关资料 | `Basic.UploadDeclarationBatch` | `mode` | 29 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=79&id=1860940741086253125) |
| Basic | CPSC电子申报 | POST | `/v1/cpsc/efiling` | 美国CPSC电子申报 | `Basic.CPSCEFiling` | `core_product, declare_type` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=77&id=1860940741086253123) |
| Basic | 停用IOSS号 | POST | `/v1/precondition-service/ioss/diable` | 停用IOSS号 | `Basic.DisableIOSS` | `ioss_code` | 3 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=57&id=1659441875962789890) |
| Basic | IOSS注册 | POST | `/v1/precondition-service/ioss/register` | 注册IOSS号 | `Basic.RegisterIOSS` | `ioss_number, ioss_type` | 26 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=19&id=1659440796508323841) |
| Basic | VAT注册 | POST | `/v1/precondition-service/vat/register` | 注册VAT税号 | `Basic.RegisterVAT` | `country_code, eori_number, importer_address, importer_name, vat_number` | 11 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=47&classify=20&id=1659442597546655745) |
| B2B | 基础信息 | GET | `/api/warehouse-info/get` | 查询揽收地址（仓库） | `B2B.GetPickupAddress` | - | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=63&id=1860940741086253106) |
| B2B | 基础信息 | GET | `/v1/basic-data/b2b/products/getlist` | 查询物流产品 | `B2B.ListProducts` | - | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=63&id=1860940741086253091) |
| B2B | 基础信息 | GET | `/v1/basic-data/b2b/products/getselfwarehouses` | 查询交货仓库 | `B2B.GetSelfWarehouses` | `product_code` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=63&id=1860940741086253099) |
| B2B | 订单修改 | POST | `/v1/order/b2b/cancel` | 订单取消 | `B2B.CancelOrder` | `waybill_number` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=60&id=1860940741086253088) |
| B2B | 订单创建 | POST | `/v1/order/b2b/create` | B2B下单 | `B2B.CreateOrder` | `country_code, currency, delivery_info, packages, product_code, receiver` | 21 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=59&id=1860940741086253084) |
| B2B | 订单修改 | POST | `/v1/order/b2b/hold` | 订单拦截 | `B2B.HoldOrder` | `remark, waybill_number` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=60&id=1860940741086253087) |
| B2B | 订单查询 | GET | `/v1/order/b2b/info/get` | 查询运单详情 | `B2B.GetOrderInfo` | `order_number` | 6 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=62&id=1860940741086253094) |
| B2B | 面单打印 | GET | `/v1/order/b2b/label/get` | 获取标签 | `B2B.GetLabel` | `order_number` | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=61&id=1860940741086253089) |
| B2B | 订单查询 | POST | `/v1/order/b2b/last-mile/get` | 查询运单末端派送商 | `B2B.GetLastMile` | - | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=62&id=1860940741086253090) |
| B2B | 运费试算 | POST | `/v1/price-trial/get_V2` | 试算物流运费 | `B2B.TrialPrice` | `country_code, weight` | 13 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=64&id=1860940741086253092) |
| B2B | 基础信息 | GET | `/v1/warehouse/b2b/address/get` | 查询仓库地址 | `B2B.GetWarehouseAddress` | - | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=63&id=1860940741086253098) |
| B2B | 基础信息 | GET | `/v1/warehouse/b2b/category/get` | 查询二级地址类型 | `B2B.GetCategory` | - | 0 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=102&classify=63&id=1860940741086253097) |
| Return | 订单创建 | POST | `/v1/openapi/order/add` | 创建退件订单 | `Return.CreateOrder` | `goods_list, handle_code, height, length, product_code, send_type, sender, warehouse_code, weight, width` | 19 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=72&id=1860940741086253114) |
| Return | 订单修改 | POST | `/v1/openapi/order/cancel` | 退件订单取消 | `Return.CancelOrder` | `order_codes` | 3 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=74&id=1860940741086253115) |
| Return | 订单查询 | GET | `/v1/openapi/order/detail` | 退件订单详情 | `Return.GetOrderDetail` | `order_code` | 4 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=73&id=1860940741086253117) |
| Return | 订单打印 | POST | `/v1/openapi/order/downloadlabels` | 获取运单标签 | `Return.GetLabels` | `order_codes` | 5 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=75&id=1860940741086253118) |
| Return | 订单修改 | POST | `/v1/openapi/order/operation` | 退件订单到仓处理 | `Return.Operate` | `order_codes, type` | 6 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=74&id=1860940741086253116) |
| Return | 订单修改 | POST | `/v1/openapi/order/transfer` | 退件订单到仓处理(转运) | `Return.Transfer` | `order_codes, receiver` | 5 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=74&id=1860940741086253120) |
| Return | 订单查询 | GET | `/v1/openapi/order/transferdetail` | 获取转运交易单详情 | `Return.GetTransferDetail` | `transfer_code` | 1 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=73&id=1860940741086253119) |
| Return | 基础信息 | GET | `/v1/openapi/product/list` | 查询退件产品 | `Return.ListProducts` | - | 2 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=71&id=1860940741086253110) |
| Return | 基础信息 | GET | `/v1/openapi/product/send-type-list` | 寄送方式查询 | `Return.ListSendTypes` | `product_code, sender_country, warehouse_country` | 1 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=71&id=1860940741086253113) |
| Return | 基础信息 | GET | `/v1/openapi/product/warehouse-list` | 获取退件仓库列表 | `Return.ListWarehouses` | `product_code` | 1 | [文档](https://open.yunexpress.cn/openApi/doc?type=dict&category=106&classify=71&id=1860940741086253111) |
