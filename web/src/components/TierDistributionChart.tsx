import { PieChart, Pie, Cell, Tooltip, Legend, ResponsiveContainer } from 'recharts';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { tierColors, type Tier } from '@/lib/colors';

interface TierData {
  name: string;
  value: number;
  tier: Tier;
}

interface TierDistributionChartProps {
  data: TierData[];
  title?: string;
  variant?: 'pie' | 'donut';
}

export function TierDistributionChart({ 
  data, 
  title = 'Tier Distribution',
  variant = 'donut'
}: TierDistributionChartProps) {
  const filteredData = data.filter(item => item.value > 0);
  const innerRadius = variant === 'donut' ? 50 : 0;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
      </CardHeader>
      <CardContent>
        <ResponsiveContainer width="100%" height={300}>
          <PieChart>
            <Pie
              data={filteredData}
              cx="50%"
              cy="50%"
              innerRadius={innerRadius}
              outerRadius={80}
              dataKey="value"
              nameKey="name"
            >
              {filteredData.map((entry, index) => (
                <Cell 
                  key={`cell-${index}`} 
                  fill={tierColors[entry.tier]} 
                />
              ))}
            </Pie>
            <Tooltip 
              formatter={(value) => [`${value} tokens`, 'Usage']}
            />
            <Legend />
          </PieChart>
        </ResponsiveContainer>
      </CardContent>
    </Card>
  );
}
