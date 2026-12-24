# FormPrint · 层序

**为拓竹打印机比较切片参数和摆盘方案。** 在本机调用 Bambu Studio，查看每个方案预计要花多少时间、用多少耗材，再决定保存哪一个。

[English](#english) · [提交反馈 / Report an issue](https://github.com/lilongdi23-hub/FormPrint/issues)

**0.9 Beta · Windows 11 x64 · 核心功能无需 AI 或 API Key**

## 你可以用它做什么？

- **选参数**　按机型、喷嘴、打印板和耗材匹配预设。对照默认值与推荐值，查看调整原因，手动修改后检查风险。
- **比较摆盘**　尝试模型旋转、换底面和移动擦料塔。通过本机试切比较总时间、空驶、耗材与支撑用时，保存选中的 3MF 工程。
- **处理多色模型**　合并相近颜色，锁定重要颜色。手办保色入口仅适用于符合要求的 X2D 单盘、单网格、同款 PLA 逐面涂色工程。
- **设置 X2D 异料支撑**　主体料打印支撑结构，副喷嘴打印接触层。检查共用板温和试切路径。

## 一次摆盘对比

同一个悬挑测试件，使用 X2D、0.4 mm 喷嘴、纹理 PEI 板、PLA Basic 主体和 PETG HF 支撑界面。

| 方案 | Studio 预计时间 | 预计耗材 |
|---|---:|---:|
| 原始摆盘 | 31 分 46 秒 | 11.31 g |
| 调整板面位置和擦料塔 | 31 分 34 秒 | 11.31 g |
| 侧放 90° | 12 分 44 秒 | 3.26 g |

这个零件侧放后无需支撑。其他模型的收益会不同，换底面也可能改变强度、接缝和外观。

## 机型与测试范围

X2D、A1 mini、A1、P1S、P1P、P2S、X1 Carbon、X1、X1E、H2S。当前 A1 mini 按单卷配置。X2D 按主喷嘴连接 AMS、副喷嘴使用外置单卷配置。

已使用 Linux 版 Bambu Studio 2.9.2.65 对以上机型进行 0.4 mm 样件试切。Windows 版本为交叉编译，尚未完成 Windows 及实体打印机验证。试切不能排除翘边、掉件或喷头碰撞。请在 Studio 打开完整工程，重新切片并检查料槽、温度、支撑及运动路径。

## 参与测试

欢迎在 [Issues](https://github.com/lilongdi23-hub/FormPrint/issues) 反馈。请附机型、喷嘴、板材、耗材、Studio 版本、复现步骤和预期结果。请勿提交 API 密钥、账户配置或未经授权的模型。

## English

FormPrint is an independent Windows desktop assistant for Bambu Lab printers. It explains recommended settings, runs local trial slices with Bambu Studio, and compares print time, travel, material use and support time. Save the layout you choose as an editable 3MF project. Core features require no AI service or API key.

Version 0.9 is a beta. Sample projects were sliced with Bambu Studio 2.9.2.65 on Linux using 0.4 mm profiles for the ten machines listed above. The Windows build and physical printers have not been verified. Review the sliced toolpaths and material assignments before printing.

FormPrint 是独立第三方项目，与拓竹官方无隶属关系。FormPrint is not affiliated with or endorsed by Bambu Lab.
