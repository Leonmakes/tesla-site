# 新增一套外观

各套外观共用同一份页面和数据，切换时不重新加载，已选的行程、月份和筛选都会保留。

1. 在 `web/themes/` 新建 `名字.css`，选择器以 `[data-skin=名字]` 开头。先覆盖 `web/styles.css` 里 `:root` 的那组变量（底色、文字、线条、图表、地图、状态色），再按需要调整布局。
2. 把名字加进三处：`web/theme.js` 的 `names`、`web/build.mjs` 的 `skins`、`web/src/skins.ts` 的 `Skin` 类型和 `skinChoices`（按钮图标也在这里）。
3. 准备页头画面，登记到 `drawLeadArt`。可以是一段 SVG，也可以是图片：把 `名字-页面名.webp` 放进 `web/art/`，构建时会复制成 `assets/art-名字-页面名.webp`，并把名字加进 `internal/site/server.go` 和 `deploy/nginx/tesla-site.conf` 的放行规则。
4. 运行 `npm run build --prefix web`，用 `index.html?skin=名字` 打开。

小岛和蛋糕的图片由 `web/scenes/scenes.js` 渲染。改完场景后运行 `node web/scenes/render.mjs`，用浏览器打开生成的页面，把图片另存到 `web/art/`。两套共用的排版在 `web/themes/toy.css`。

## 约束

- 页面的内容安全策略不允许内联样式、`data:` 图片、外部字体和任何外部请求。SVG 图形用类名，颜色放进 CSS。
- 正文对比度不低于 4.5:1，键盘焦点要看得见，系统开启“减少动态效果”时不能有位移动画。
- 在 1440、1024、390、360 四种宽度下不能出现横向滚动。
- 画的图形要原创，不要放进受版权保护的角色。3D 车模见 [车模说明](../web/models/README.md)。
