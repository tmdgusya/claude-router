import { PieChart, Pie, Cell, Tooltip, Legend, ResponsiveContainer } from 'recharts';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { providerColors, type Provider } from '@/lib/colors';

interface ProviderData {
  name: string;
  value: number;
  provider: Provider;
}

interface ProviderPieChartProps {
  data: ProviderData[];
  title?: string;
}

export function ProviderPieChart({ 
  data, 
  title = 'Provider Distribution' 
}: ProviderPieChartProps) {
  const filteredData = data.filter(item => item.value > 0);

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
              outerRadius={80}
              dataKey="value"
              nameKey="name"
            >
              {filteredData.map((entry, index) => (
                <Cell 
                  key={`cell-${index}`} 
                  fill={providerColors[entry.provider]} 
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
