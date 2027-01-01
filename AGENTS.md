# Tofo 版本管理

版本号变更的提交必须在测试和打包通过后创建对应的 Git 标签（例如 `v0.4.0-alpha.1`），标签指向该版本提交。发布时推送同名标签，预发布版在 GitHub Releases 中标记为 Pre-release。不得移动已发布的标签。

Android 重构在 feature/android-liteferry 分支进行。合并 main 前需用户验收确认。
