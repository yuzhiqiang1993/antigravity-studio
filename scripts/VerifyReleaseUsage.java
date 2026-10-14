import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.Map;

public class VerifyReleaseUsage {
    private static final String AGGREGATOR = "com.yuzhiqiang.antigravity.data.usage.UsageAggregator";
    private static final String STATS = "com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats";

    public static void main(String[] args) throws Exception {
        if (args.length != 1) {
            throw new IllegalArgumentException("Usage: VerifyReleaseUsage.java <mapping-file>");
        }
        Map<String, String> names = new LinkedHashMap<>();
        try (var lines = Files.lines(Path.of(args[0]))) {
            lines.filter(line -> line.startsWith(AGGREGATOR + " -> ") ||
                            line.startsWith(AGGREGATOR + "$") || line.startsWith(STATS + " -> "))
                    .forEach(line -> {
                        String[] pair = line.split(" -> ", 2);
                        names.put(pair[0], pair[1].substring(0, pair[1].length() - 1));
                    });
        }
        if (!names.containsKey(AGGREGATOR)) {
            throw new IllegalStateException("UsageAggregator is missing from release mapping");
        }

        int verified = 0;
        boolean hasAggregation = false;
        for (var entry : names.entrySet()) {
            if (entry.getKey().equals(STATS)) continue;
            Class<?> target = Class.forName(entry.getValue(), false, VerifyReleaseUsage.class.getClassLoader());
            // 元数据解析会触发 JVM 校验，但不会初始化服务、访问用户数据或发送网络请求。
            Method[] methods = target.getDeclaredMethods();
            target.getDeclaredConstructors();
            if (entry.getKey().equals(AGGREGATOR)) {
                for (Method method : methods) {
                    hasAggregation |= method.getReturnType().getName().equals(names.getOrDefault(STATS, STATS));
                }
            }
            verified++;
        }
        if (!hasAggregation) {
            throw new IllegalStateException("Release UsageAggregator has no aggregation method");
        }
        System.out.println("Verified release usage bytecode: " + verified + " classes");
    }
}
