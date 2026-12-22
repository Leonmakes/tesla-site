# 车模

写实外观默认显示 `vehicle.model` 指定的车，找不到同名车模就不显示这套外观。放入两台以上时，概览页会出现车型切换。

| 名字 | 车型 | 状态 |
| --- | --- | --- |
| `model-y-2025` | Model Y 焕新版 | 已放入 |
| `model-y-2020` | Model Y 老款 | 待放入 |
| `model-3-2024` | Model 3 焕新版 | 已放入 |
| `model-3-2017` | Model 3 老款 | 待放入 |

## 放入一台

1. 找一个许可允许再分发的 `.glb`，先看它有哪些材质：
   `node web/car3d/pack.mjs 下载的.glb --list`
2. 新建 `名字.json`，写明显示名（`name`）、标题、作者、来源、许可（会显示在“关于”页）、车长（米）、让车头朝 +x 要转的角度，以及哪些材质是车漆、玻璃和灯：

   ```json
   { "name": "Model Y", "title": "…", "author": "…", "source": "https://…", "license": "CC BY 4.0",
     "length": 4.8, "turn": 90, "materials": { "Paint": { "role": "paint" }, "Glass": { "role": "glass", "alpha": 0.6 }, "Lamp": { "role": "light" } } }
   ```

3. 打包成网站用的 `名字.car`：`node web/car3d/pack.mjs 下载的.glb 名字`
4. 更新上表和下面的署名。

原始 `.glb` 不提交。

## 署名

车模按各自的许可使用，不随本仓库的 MIT 协议。

- `model-y-2025`：[2025 Tesla Model Y](https://sketchfab.com/3d-models/2025-tesla-model-y-619601e7800d418da5922c4fa7833f74)，作者 [BloxBloger](https://sketchfab.com/BloxBloger)，[CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/)，**不可商用**。改动：减面、压缩、重新设定颜色和材质。
- `model-3-2024`：[Tesla model 3 2024](https://sketchfab.com/3d-models/tesla-model-3-2024-36c52f3f89f6439c90310f14e8ff33f2)，作者 [brandonleong28](https://sketchfab.com/brandonleong28)，[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。改动同上。
