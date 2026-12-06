// rambo-sensors: prints one JSON line of CPU temperature/load/power every N seconds
// using LibreHardwareMonitorLib (needs the PawnIO driver). Started and read by
// home-remote-agent over stdout; writes nothing to disk.
using System;
using System.Globalization;
using System.Threading;
using LibreHardwareMonitor.Hardware;

class RamboSensors
{
    static string F(float v) { return v.ToString("0.0", CultureInfo.InvariantCulture); }
    static string Esc(string s) { return s.Replace("\\", "\\\\").Replace("\"", "'"); }

    static int Main(string[] args)
    {
        int interval = 20;
        if (args.Length > 0) int.TryParse(args[0], out interval);
        if (interval < 2) interval = 2;
        bool once = args.Length > 1 && args[1] == "--once";
        Computer c = new Computer();
        c.IsCpuEnabled = true;
        try { c.Open(); }
        catch (Exception e) { Console.WriteLine("{\"ok\":false,\"err\":\"open: " + Esc(e.Message) + "\"}"); return 2; }
        while (true)
        {
            float temp = float.NaN, pkgTemp = float.NaN, maxTemp = float.NaN, load = float.NaN, power = float.NaN;
            foreach (IHardware h in c.Hardware)
            {
                if (h.HardwareType != HardwareType.Cpu) continue;
                h.Update();
                foreach (ISensor s in h.Sensors)
                {
                    if (!s.Value.HasValue) continue;
                    float v = s.Value.Value;
                    if (s.SensorType == SensorType.Temperature)
                    {
                        if (s.Name.Contains("Tctl") || s.Name.Contains("Tdie")) temp = v;
                        else if (s.Name.Contains("Package")) pkgTemp = v;
                        if (float.IsNaN(maxTemp) || v > maxTemp) maxTemp = v;
                    }
                    else if (s.SensorType == SensorType.Load && s.Name == "CPU Total") load = v;
                    else if (s.SensorType == SensorType.Power && s.Name.Contains("Package")) power = v;
                }
            }
            if (float.IsNaN(temp)) temp = !float.IsNaN(pkgTemp) ? pkgTemp : maxTemp;
            string line;
            if (float.IsNaN(temp) || temp <= 0)
                line = "{\"ok\":false,\"err\":\"no cpu temperature sensor (PawnIO driver missing?)\"}";
            else
                line = "{\"ok\":true,\"tempC\":" + F(temp) + ",\"loadPct\":" + F(float.IsNaN(load) ? 0 : load) + ",\"powerW\":" + F(float.IsNaN(power) ? 0 : power) + "}";
            try { Console.WriteLine(line); Console.Out.Flush(); }
            catch { break; } // parent went away
            if (once) break;
            Thread.Sleep(interval * 1000);
        }
        try { c.Close(); } catch { }
        return 0;
    }
}
