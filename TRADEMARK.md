# Trademark & Brand Policy

Pursuant to Section 7(e) of the GNU Affero General Public License v3.0 (AGPL-3.0), the open-source license in [`LICENSE`](LICENSE) grants rights to the **source code** of KidsTV, and does **not** grant permission to use the KidsTV name, logos, icons, or official distribution identifiers in a way that implies endorsement or official origin.

## 1. Reserved Brand Assets

The following assets and identifiers are reserved by the author (**Kairos**, `https://github.com/k7airos`):

- **Product Name:** `KidsTV`
- **App Icons, TV Banners & Brand Artwork:**
  - `assets/brand/` (all official logo and icon sources)
  - `clients/android-tv/app/src/main/res/drawable/tv_banner.*`
  - `clients/android-tv/app/src/main/res/mipmap-*/ic_launcher.*`
  - `clients/nsgo-app/assets/`
- **Application Identifiers:** `store.akang.kidstv` (and any sub-identifiers such as `store.akang.kidstv.debug` or `store.akang.kidstv.companion`) across Android, Android TV, iOS, iPadOS, tvOS, and macOS.
- **Official Distribution & Infrastructure:** `kidstv.akang.store`, `akang.store/kidstv/`, and official signed releases published by `k7airos`.

## 2. Forks and Unofficial Builds

You are welcome to fork, modify, self-host, and redistribute KidsTV under the terms of the GNU Affero General Public License v3.0 (AGPL-3.0). However, if you distribute modified builds, repackaged binaries, or publicly hosted instances to third parties, you **must**:

1. **Choose a distinct product name** (do not call your build or hosted service `KidsTV` or use a confusingly similar name).
2. **Replace the official app icons, TV banners, and brand artwork** with your own assets.
3. **Change the application identifier** (`applicationId` / Bundle Identifier) so your build does not overwrite or collide with official KidsTV installations or user data.
4. **Remove or replace any official update or distribution endpoints** so unofficial builds never query `akang.store` or claim to be official builds.
5. **State clearly** that your build or hosted service is an unofficial fork based on KidsTV, while preserving copyright notices and AGPL-3.0 source-availability obligations (including Section 13 network-interaction source disclosure for hosted instances).

Personal, non-redistributed local builds compiled from unmodified source for your own family devices or home NAS do not require renaming.

## 3. Commercial Dual Licensing & Custom Development

If you or your organization would like to:

- License KidsTV under a **commercial / proprietary license** (without AGPL-3.0 copyleft or network-source disclosure obligations),
- White-label, embed, or operate KidsTV as a commercial product, institutional learning platform, or SaaS offering, or
- Commission custom multi-platform TV / Companion client or curriculum-engine development,

please contact: **ancient1@agent.qq.com**
