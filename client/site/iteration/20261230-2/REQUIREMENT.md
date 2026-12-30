# Iteration 20261230-2：站点思考强度与模型强度选择

## 第一性原则

+ 本迭代站点需求和实现限于 site 模块及其子目录。
+ 强度选择按入口隔离：居中聊天按 chatId 保存，备忘录随任务保存，飞书和邮件随各自插件配置保存；不写入 Agent 全局配置，也不在这些范围之间共享。

## 技术规范

+ 遵守整体设计文档 ../../../DESIGN.md 和站点设计文档 ../../DESIGN.md。
+ 沿用现有单页结构、会话状态持久化及同源请求链路。
+ reasoning_effort 保持原字段名、原上报位置和原用途，不随本需求改动。

## 需求

+ 居中聊天、备忘录、飞书和邮件的 Thinking 配置统一使用一个三步浮层，标题左对齐，并按模型强度、思考强度、目标校验的顺序配置。标题随当前步骤显示“模型强度”“思考强度”或“目标校验”。
+ 思考强度仍使用 low、medium、high 三档，并按既有合同上报 metadata.reasoning_effort。
+ 新会话默认模型强度为 Auto，默认思考强度为 Medium。模型强度按 Fast、Auto、Deep 顺序提供三档；Auto 表示不指定模型强度，不发送 metadata.capability_level，Fast 和 Deep 分别上报 fast、deep。
+ Thinking 开启时，无论用户是否主动点击 Medium，都发送 metadata.reasoning_effort=medium；显式选择 Low 或 High 时分别发送 low 或 high。Thinking 关闭时同时省略 metadata.reasoning_effort 和 metadata.capability_level，即使会话中保留了上次选择。
+ capability_level 是可选的请求 metadata 字段，放在 metadata 内，与 metadata.complexity 和 metadata.reasoning_effort 同级。选 Auto 时完全省略该 metadata 属性。
+ 点击开启 Thinking 后依次进入模型强度、思考强度、目标校验步骤。每一步都必须点击一个选项才进入下一步，包括默认的 Auto 和 Medium；点击 Auto 仍表示未指定模型强度，不发送 capability_level。第三步选择开启或不开启后，立即提交整套设置并开启 Thinking。
+ 流程中提供回退图标；回退保留本次草稿选择。关闭浮层或取消流程会放弃本次所有选择，不更改原会话或当前操作状态。
+ 居中聊天的模型强度及思考强度状态按 chatId 保存，切换会话、恢复会话及排队发送均使用对应会话的设置。每次进入或切换会话时读取该会话的 Thinking 开关；缺少状态时按关闭处理，并立即同步界面，不能沿用上一会话的开关显示。当前会话的 Thinking 状态优先于排队请求中捕获的旧值。备忘录按任务保存强度设置；飞书和邮件按插件配置保存强度设置。
+ Thinking 开启时总是上报 metadata.reasoning_effort；未改选时使用默认 medium，显式选择 Low 或 High 时分别上报 low 或 high。Thinking 关闭时不发送 reasoning_effort 或 capability_level，即使相应入口仍保存上次的值。
+ 备忘录、飞书和邮件在创建任务或发起对应请求时使用各自配置中完成的选择。备忘录按任务保存 Auto/Fast/Deep 状态，之后只在 Fast 或 Deep 时将档位加入任务执行请求的 metadata。
+ 所有备忘录展示点（创建确认、元数据列表和预览、明细列表、忽略/查看确认、查询结果及引导预览）统一使用标签“等级”，并将模型等级和思考等级用“/”组合展示，例如 `fast/low`。Auto 显示为 `auto`；Thinking 关闭时显示 `auto/auto`。

## 技术方案与实现约束

+ 复用居中聊天、备忘录和插件的浮层容器，按 model、reasoning、verify 三个步骤管理未提交草稿；标题左对齐，首步不显示回退图标，第二、三步显示回退图标，右上角关闭始终取消整个流程。
+ 模型步骤按 Fast、Auto、Deep 顺序显示，默认选中 Auto，但用户仍需点击 Auto 才能进入思考强度步骤。点击 Auto 表示未指定模型强度；Fast/Deep 分别映射 capability_level=fast/deep。不得上报 Auto、capability_enabled 或单独名为 capability 的 metadata 属性。
+ 完成目标校验选择前不得写入会话或操作状态。用户在最后一步选择开启或不开启时，一次性提交 Thinking、reasoning_effort、模型档位和 verify 状态；默认思考强度 Medium 即使用户只点击默认项继续，也必须保存，并在 Thinking 开启时发送 metadata.reasoning_effort=medium。
+ 中心聊天的普通发送、排队发送及恢复请求使用目标会话最新状态；Thinking 关闭时不传 reasoning_effort 或 capability_level。备忘录任务与飞书、邮件插件请求仅在 Thinking 开启时传递这两项强度设置；关闭 Thinking 后保存或执行任务时不带旧选项。
+ 不新增旧会话数据迁移或回填逻辑；缺少新模型强度状态时按未启用处理。

## 验收标准

+ 四类入口均按模型强度、思考强度、目标校验顺序进入统一流程，并显示当前步骤的左对齐标题；首步不显示回退图标，后续步骤显示回退图标。
+ Fast、Auto、Deep 选项均需点击后推进到思考强度步骤；默认显示 Auto，点击 Auto 后仍不发送 metadata.capability_level，Fast/Deep 分别发送 fast/deep。
+ 思考强度默认显示 Medium，选项显示 Low、Medium、High；用户需点击选项后才能进入目标校验。Thinking 开启时，即使用户只点击默认 Medium，也上报既有 metadata.reasoning_effort=medium。
+ 目标校验必须明确选择开启或不开启；选择任一项即提交整套设置。返回上一步保留草稿，关闭浮层或取消流程不会修改原设置。
+ 所有备忘录展示点都使用“等级”标签；Thinking 开启时以 `模型等级/思考等级` 展示（例如 `fast/low`），Auto 显示 `auto`，Thinking 关闭时显示 `auto/auto`。
+ 居中聊天切换、恢复和排队发送均使用各自 chatId 的强度设置；切换后 Thinking 开关应与目标会话的布尔状态一致，缺少状态按关闭显示。备忘录设置属于各自任务；飞书和邮件设置属于各自插件配置。
+ 备忘录、飞书和邮件请求遵循相同的步骤、提交与 Auto/Fast/Deep 上报规则。

## 相关实现位置

+ index.html：强度浮层、会话状态、聊天请求 metadata、备忘录任务及插件请求。
+ Integration 与 Proxy：接收并透传站点请求字段，持久化和执行备忘录/插件任务。
