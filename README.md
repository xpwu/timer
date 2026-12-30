# timer
crontab 类型及 delay 类型的定时器服务，并带有重试机制。
比 linux 的 crontab 功能更多，也更方便管理及控制。  
  
  
## fixed
1、实现Linux crontab的功能；   
2、每一个固定的时间点都会回调任务，服务重启后，会补齐没有执行的延时服务；   
```
api: setfixed   幂等

request:
{
  crontimes: [string]   // * * * * *  (linux crontab) 格式的字符串数组
  ver: int // 版本号，设置的版本号必须大于之前的，否则设置不起作用
}

response:
{
  ok: bool  // true: 调用成功；false: 调用失败
  errstring: string  // ok==false 时的错误信息
  // 如下参数 ok==true 时才有意义。（如有必要，调用方可以通过以下参数核对本次调用是否起作用，绝大场景中，没此必要）
  oldver: int  // 本次接口执行前，timer 服务中存的版本号
  nowver: int  // 本次结构执行后，timer 服务中的最新版本号
}

```

## delay
1、延时任务，延时的时间不小于设定的时间；  
2、服务重启后，会补齐没有执行的延时服务；  
```
api: adddelay  幂等

request: {
  id: string  // 一条 delay 的唯一标识
  time: int  // 执行时间点，单位 s . 多次用同一个 id 设置不同的 time, 以 timer 最后收到的为准
}

response: (空 json)
{
}

```

## callback 
1、按照一定的时间规律重试，超过20天仍然没有成功，则可能不再重试  
2、回调服务需要幂等  

```
api：从配置文件读取，http协议

request：
{
  seq: int
  id: string
  type: int
}

response: http 200 --- 即表示成功，否则失败

```

### Fixed 回调   
1、type = 0    
2、id: 透传 crontime, 调用 setfixed 接口时，设置的 crontime    
3、seq: 该 crontime 的执行时间点，单位 s. 假定本次回调的 seq=n (无关 n < now 或者 n > now), 则 "seq < n" 的所有执行点都不再有回调，
"seq > n" 的执行点在后续时间会陆续回调     
4、调用 setfixed 接口时，新增的 crontime, 会推算出小于 now 的最后执行点回调第一次   


### Delay 回调
1、type = 1   
2、id: 透传调用 adddelay 时，指定的 id   
3、seq: 透传调用 adddelay 时，指定的 time，与 now 没有绝对关系，如果小于 now, 则可能是在重试之前调用失败或者还未来得及调用的回调

### Recover 回调
1、该回调会在 timer 服务重启时调用，方便应用服务方核对 timer 服务中的任务是否与自己设定的一致     
2、type = 2     
3、id: 成功调用 adddelay 设置的最新的 delay 任务。最新逻辑关系：1) time 更大的更新；2) 如果 time 相同，则按照字母序比较 id, 越大的越新      
4、seq: 最新的 fixed 任务的版本号     
5、应用服务方应完成：1) 补偿执行所有不在 timer 中但应该被执行的 delay 任务；2) 添加所有不在 timer 中的 delay 任务; 3) 
如果 id 不属于曾经设置过的 delay 任务，则需要重设 fixed 任务(建议先 clear fixed，再添加)，如果 id 存在，
但是 seq 不等于最新的 fixed 任务的版本，也需要重设 fixed 任务     
6、此接口并不对恶意篡改数据库的情况作为任意承诺，主要应对 timer 的工作数据库遗失情况，对于调用 adddelay 失败的接口，不作任何承诺   


## 其它接口
1、getfixed 获取最新的 fixed 任务
```
request:  (空 json)
{
}

response: 
{
  crontimes: [string]
  ver: int // 最新的版本号
}

```

2、clear 清空
```
request: 
{
  type: int // type = 0: 清空 fixed 任务；type = 1: 清空 delay 任务
}

response:  (空 json)
{
}

```

## 使用建议
1、单体部署，以免没必要的重复回调，做好 crash 后的自动拉起   
2、所有回调都需要幂等，实现好 recover 回调，则所有提交给 timer 的任务，都有一次确定性的回调，要么是 delay/fixed 回调, 要么是 recover 回调   
3、应用服务在自己重启时或者必要的逻辑中，应该去补偿执行点小于 now 的 delay 任务；在每一次 fixed 回调时，
应该去补偿执行该 fixed 任务中小于回调 seq 执行点的所有未执行任务
