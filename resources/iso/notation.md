**第一步：断网安装 Ubuntu 22.04.2。**



避免安装过程中下载更新。



**第二步：安装完成后确认内核版本。**
```
uname -r
```

**第三步：锁定 HWE 内核元软件包。**
```css
sudo apt-mark hold linux-generic-hwe-22.04
sudo apt-mark hold linux-image-generic-hwe-22.04
sudo apt-mark hold linux-headers-generic-hwe-22.04
```

**第四步：确认锁定状态。**
```
apt-mark showhold

这样是否可行，快速回答
```