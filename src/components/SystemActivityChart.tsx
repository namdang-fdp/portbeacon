import { useId, useMemo } from "react";
import {
  Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis,
  type TooltipContentProps,
} from "recharts";

export type SystemSample = {
  at: number;
  cpu: number | null;
  memory: number | null;
  gpu: number | null;
};

export type SeriesKey = Exclude<keyof SystemSample, "at">;
export type Series = { id: SeriesKey; label: string };

export const percent = (value: number) => Math.round(Math.max(0, Math.min(100, value)));

export function SystemActivityChart({
  samples, series, locale, label, empty,
}: {
  samples: SystemSample[];
  series: Series[];
  locale: string;
  label: string;
  empty: string;
}) {
  const gradientId = useId().replace(/[^a-zA-Z0-9_-]/g, "");
  const end = samples[samples.length - 1]?.at ?? Date.now();
  const start = Math.min(samples[0]?.at ?? end, end - 30_000);
  const readable = series.filter(({ id }) => samples.some((sample) => sample[id] !== null));
  const showSeconds = end - start < 120_000;
  const tickFormat = useMemo(() => new Intl.DateTimeFormat(locale, {
    hour: "2-digit", minute: "2-digit", ...(showSeconds ? { second: "2-digit" } : {}),
  }), [locale, showSeconds]);
  const hoverFormat = useMemo(() => new Intl.DateTimeFormat(locale, {
    hour: "2-digit", minute: "2-digit", second: "2-digit",
  }), [locale]);

  const data = useMemo(() => {
    const points: SystemSample[] = [];
    for (const sample of samples) {
      const previous = points[points.length - 1];
      if (previous && sample.at - previous.at > 15_000) {
        points.push({ at: (previous.at + sample.at) / 2, cpu: null, memory: null, gpu: null });
      }
      points.push(sample);
    }
    return points;
  }, [samples]);
  const tickInterval = end - start < 120_000 ? 10_000 : end - start <= 5 * 60_000 ? 60_000
    : end - start <= 15 * 60_000 ? 3 * 60_000 : 5 * 60_000;
  const ticks = [];
  for (let tick = Math.ceil(start / tickInterval) * tickInterval; tick <= end; tick += tickInterval) {
    ticks.push(tick);
  }

  return (
    <div className="home-chart" dir="ltr">
      <ResponsiveContainer width="100%" height="100%" minWidth={0}>
        <AreaChart
          accessibilityLayer
          aria-label={label}
          data={data}
          margin={{ top: 10, right: 14, left: 0, bottom: 2 }}
        >
          <defs>
            {series.map(({ id }) => (
              <linearGradient key={id} id={`${gradientId}-${id}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={`var(--home-${id})`} stopOpacity={0.31} />
                <stop offset="100%" stopColor={`var(--home-${id})`} stopOpacity={0.025} />
              </linearGradient>
            ))}
          </defs>
          <CartesianGrid vertical={false} stroke="var(--border)" strokeDasharray="3 4" />
          <XAxis
            dataKey="at"
            type="number"
            scale="time"
            domain={[start, end]}
            ticks={ticks}
            minTickGap={22}
            tickFormatter={(time: number) => tickFormat.format(time)}
            tickLine={false}
            axisLine={false}
            tickMargin={12}
          />
          <YAxis
            type="number"
            domain={[0, 100]}
            ticks={[0, 25, 50, 75, 100]}
            tickFormatter={(value: number) => `${value}%`}
            tickLine={false}
            axisLine={false}
            tickMargin={6}
            width={43}
          />
          <Tooltip
            isAnimationActive={false}
            cursor={{ stroke: "var(--border-control)", strokeDasharray: "4 3" }}
            content={(props) => <ChartTooltip {...props} format={hoverFormat} />}
          />
          {readable.map(({ id, label: name }) => (
            <Area
              key={id}
              type="monotone"
              dataKey={id}
              name={name}
              stroke={`var(--home-${id})`}
              strokeWidth={2.25}
              fill={`url(#${gradientId}-${id})`}
              isAnimationActive={false}
              dot={samples.filter((sample) => sample[id] !== null).length === 1 ? { r: 3 } : false}
              activeDot={{ r: 4, stroke: "var(--surface)", strokeWidth: 2 }}
            />
          ))}
        </AreaChart>
      </ResponsiveContainer>
      {readable.length === 0 && <p className="home-chart__empty" dir="auto" role="status">{empty}</p>}
    </div>
  );
}

function ChartTooltip({ active, label, payload, format }: TooltipContentProps & {
  format: Intl.DateTimeFormat;
}) {
  if (!active || typeof label !== "number" || !payload.length) return null;
  return (
    <div className="home-tooltip" dir="auto">
      <strong>{format.format(label)}</strong>
      {payload.map((entry) => (
        typeof entry.value === "number" && (
          <span className="home-tooltip__row" key={String(entry.dataKey)}>
            <i style={{ backgroundColor: entry.color }} />
            {entry.name}
            <b>{percent(entry.value)}%</b>
          </span>
        )
      ))}
    </div>
  );
}
